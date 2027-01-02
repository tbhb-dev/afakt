// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktworkloadproxy

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"net"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/guestclient"
	guest "go.tbhb.dev/afakt/internal/httpapi/guest"
	"go.tbhb.dev/afakt/internal/platform/spiffe/guestcheck"
)

// fakePort gives the connections that a test puts into it.
type fakePort struct {
	conns  chan net.Conn
	closed chan struct{}
	once   sync.Once
	taken  atomic.Int32
}

func newFakePort() *fakePort {
	return &fakePort{
		conns: make(chan net.Conn, 16), closed: make(chan struct{}),
		once: sync.Once{}, taken: atomic.Int32{},
	}
}

func (p *fakePort) Accept() (net.Conn, error) {
	select {
	case <-p.closed:
		return nil, net.ErrClosed
	default:
	}

	select {
	case conn, open := <-p.conns:
		if !open {
			return nil, net.ErrClosed
		}

		p.taken.Add(1)

		return conn, nil
	case <-p.closed:
		return nil, net.ErrClosed
	}
}

func (p *fakePort) Close() error {
	p.once.Do(func() { close(p.closed) })

	return nil
}

func (*fakePort) Addr() net.Addr { return &net.UnixAddr{Name: "guest", Net: "unix"} }

func (p *fakePort) isClosed() bool {
	select {
	case <-p.closed:
		return true
	default:
		return false
	}
}

// signing is a port, the identity that the proxy has, and the guest of the boot.
type signing struct {
	t        *testing.T
	port     *fakePort
	identity guestclient.Identity
	peer     guestcheck.Host
}

func newSigning(t *testing.T) signing {
	t.Helper()

	document, peer := linkKeys(t)
	document.ServerSocket = "/unused"

	var sent bytes.Buffer

	err := document.Encode(&sent)
	if err != nil {
		t.Fatal(err)
	}

	module, err := New(quiet(&sent))
	if err != nil || module == nil {
		panic(err) // nilaway doesn't know that t.Fatal ends the test.
	}

	return signing{t: t, port: newFakePort(), identity: module.identity, peer: peer}
}

// connect puts a new connection into the port, and returns the other end.
func (s signing) connect() net.Conn {
	s.t.Helper()

	host, far := socketPair(s.t.Context(), s.t)
	if host == nil || far == nil {
		panic("no connection") // nilaway doesn't know that socketPair never returns nil.
	}

	s.t.Cleanup(func() { _ = far.Close() })

	s.port.conns <- host

	return far
}

// guest connects as the boot's guest, which serves routes, or its whole API without them.
func (s signing) guest(routes *http.ServeMux) {
	s.t.Helper()

	handler, err := guest.New(guest.Deps{Guest: fakeGuest{
		Operations: nil, orders: nil, queries: nil, answers: nil,
	}})
	if err != nil || handler == nil {
		panic(err) // nilaway doesn't know that t.Fatal ends the test.
	}

	if routes == nil {
		routes = http.NewServeMux()
		handler.RegisterHTTP(routes)
	}

	far := s.connect()
	ctx, cancel := context.WithCancel(context.Background())
	served := make(chan struct{})

	go func() {
		defer close(served)

		_ = handler.Serve(ctx, far, s.peer, routes)
	}()

	s.t.Cleanup(func() {
		cancel()
		<-served
	})
}

func (s signing) signIn(ctx context.Context) (*guestclient.Session, error) {
	s.t.Helper()

	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()

	session, err := signIn(ctx, s.port, s.identity)
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		s.t.Error("the sign-in ended only with the test's time")
	}

	return session, err
}

// closedSoon says whether the proxy has closed its end of the connection with far.
func closedSoon(far net.Conn) bool {
	_ = far.SetReadDeadline(time.Now().Add(10 * time.Second))

	var timeout net.Error

	for {
		_, err := far.Read(make([]byte, 1024))
		if err != nil {
			return !errors.As(err, &timeout) || !timeout.Timeout()
		}
	}
}

// Liveness: a stray connection, and one that says nothing, don't cost the boot. Safety: the first try that works is
// the only session, and it ends the port and the other tries.
func TestAStrayConnectionDoesNotCostTheBoot(t *testing.T) {
	t.Parallel()

	around := newSigning(t)
	_ = around.connect().Close()

	silent := around.connect()

	around.guest(nil)

	session, err := around.signIn(t.Context())
	if err != nil || session == nil {
		t.Fatal(err)

		return
	}

	defer func() { _ = session.Close() }()

	if !around.port.isClosed() || !closedSoon(silent) {
		t.Error("the port or another try stayed open after the sign-in")
	}
}

// Safety: a guest that finishes the handshake and breaks the protocol gets no other try.
func TestAViolationEndsTheSignIn(t *testing.T) {
	t.Parallel()

	around := newSigning(t)
	routes := http.NewServeMux()
	routes.HandleFunc("POST /v1/hello", func(writer http.ResponseWriter, _ *http.Request) {
		_, _ = writer.Write([]byte(strings.Repeat("x", 8<<20)))
	})
	around.guest(routes)

	session, err := around.signIn(t.Context())
	if session != nil || !errors.Is(err, guestclient.ErrViolation) || !around.port.isClosed() {
		t.Fatalf("got %v, and a closed port: %t", err, around.port.isClosed())
	}
}

// countedConn counts the bytes that arrive.
type countedConn struct {
	net.Conn

	read atomic.Int64
}

func (c *countedConn) Read(data []byte) (int, error) {
	n, err := c.Conn.Read(data)
	c.read.Add(int64(n))

	return n, errors.Join(err)
}

// held is a connection of the guest whose handshake runs: it has the host's answer, and holds back its own end.
type held struct {
	finish chan struct{} // Close it to complete the handshake.
	done   chan error    // how it ended
}

// hold starts such a handshake on conn, and closes conn once it has completed, so that no session comes of it.
func (s signing) hold(ctx context.Context, conn net.Conn) held {
	s.t.Helper()

	made := held{finish: make(chan struct{}), done: make(chan error, 1)}
	config := s.peer.ClientConfig()
	check := config.VerifyConnection
	running := make(chan struct{})
	config.VerifyConnection = func(state tls.ConnectionState) error {
		close(running)
		<-made.finish

		return check(state)
	}

	go func() {
		err := tls.Client(conn, config).HandshakeContext(ctx)
		_ = conn.Close()

		made.done <- err
	}()

	select {
	case <-running:
	case <-ctx.Done():
		s.t.Error("the handshake didn't start")
	}

	return made
}

// Safety: the guest shows no certificate, so the first connection whose handshake completes is the only one of the
// boot. Another gets nothing, also while that handshake still runs, and also if the session then fails.
func TestASecondConnectionGetsNothing(t *testing.T) {
	t.Parallel()

	around := newSigning(t)

	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()

	first := around.connect()
	second := &countedConn{Conn: around.connect(), read: atomic.Int64{}}

	signedIn := make(chan error, 1)

	go func() {
		session, err := around.signIn(ctx)
		if session != nil {
			_ = session.Close()
		}

		signedIn <- err
	}()

	running := around.hold(ctx, first)
	secondDone := make(chan error, 1)

	go func() {
		secondDone <- tls.Client(second, around.peer.ClientConfig()).HandshakeContext(ctx)
	}()

	// A host that took both would have answered the second one by now.
	time.Sleep(200 * time.Millisecond)

	during := second.read.Load()

	close(running.finish)

	completed, ended := <-running.done, <-signedIn
	if completed != nil || ended == nil || errors.Is(ended, guestclient.ErrHandshake) {
		t.Errorf("the first handshake: %v, and the sign-in: %v", completed, ended)
	}

	cancel()

	refused := <-secondDone
	if got := second.read.Load(); refused == nil || during != 0 || got != 0 ||
		!around.port.isClosed() {
		t.Errorf("the second connection got %d bytes, then %d in all: %v", during, got, refused)
	}
}

// Liveness: a handshake that fails after the host has answered it gives up its turn.
func TestAFailedHandshakeGivesUpItsTurn(t *testing.T) {
	t.Parallel()

	around := newSigning(t)

	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()

	stray := around.connect()
	signedIn := make(chan error, 1)

	go func() {
		session, err := around.signIn(ctx)
		if session != nil {
			_ = session.Close()
		}

		signedIn <- err
	}()

	// It takes the host's answer, and refuses the certificate.
	config := around.peer.ClientConfig()
	config.VerifyConnection = func(tls.ConnectionState) error { return errNoGuest }

	refused := tls.Client(stray, config).HandshakeContext(ctx)
	if !errors.Is(refused, errNoGuest) {
		t.Fatalf("the stray handshake: %v", refused)
	}

	around.guest(nil)

	err := <-signedIn
	if err != nil {
		t.Error(err)
	}
}

// Safety: at most maxSignIns connections try at once.
func TestFewTriesRunAtOnce(t *testing.T) {
	t.Parallel()

	around := newSigning(t)
	silent := make([]net.Conn, 0, maxSignIns+1)

	for range maxSignIns + 1 {
		silent = append(silent, around.connect())
	}

	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)

	go func() {
		_, err := around.signIn(ctx)
		done <- err
	}()

	// A try that ran over the limit would take the last connection at once.
	time.Sleep(200 * time.Millisecond)

	if got := around.port.taken.Load(); got != maxSignIns {
		t.Errorf("%d tries run at once, want %d", got, maxSignIns)
	}

	cancel()

	err := <-done
	if err == nil {
		t.Error("signed in without a guest")
	}

	for _, far := range silent[:maxSignIns] {
		if !closedSoon(far) {
			t.Error("a try outlived the sign-in")
		}
	}
}

// Liveness: a port that ends without a connection ends the sign-in.
func TestNoGuest(t *testing.T) {
	t.Parallel()

	around := newSigning(t)
	close(around.port.conns)

	session, err := around.signIn(t.Context())
	if session != nil || !errors.Is(err, errNoGuest) {
		t.Fatalf("got %v", err)
	}
}
