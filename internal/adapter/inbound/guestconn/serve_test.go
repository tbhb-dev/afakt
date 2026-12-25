// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package guestconn_test

import (
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net"
	"net/http"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
	"unicode/utf8"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/adapter/inbound/guestconn"
	shared "go.tbhb.dev/afakt/internal/support/guestconn"
)

// memory is a listener for connections in memory.
type memory struct {
	conns  chan net.Conn
	closed chan struct{}
	once   sync.Once
}

func (m *memory) Accept() (net.Conn, error) {
	select {
	case conn := <-m.conns:
		return conn, nil
	case <-m.closed:
		return nil, net.ErrClosed
	}
}

func (m *memory) Close() error {
	m.once.Do(func() { close(m.closed) })

	return nil
}

func (*memory) Addr() net.Addr { return &net.UnixAddr{Name: "memory", Net: "unix"} }

func newMemory() *memory {
	//nolint:exhaustruct_v5 // the once starts at zero
	return &memory{conns: make(chan net.Conn), closed: make(chan struct{})}
}

// errortype has to know how the type is used.
var _ error = (*tls.CertificateVerificationError)(nil)

// workload runs Serve and dials it as the guest does.
type workload struct {
	listener *memory
	guest    shared.Guest
	upstream chan *upstream // what each tunnel was connected to
	ended    chan error
	control  chan *guestconn.Control
	exited   chan guestv1.ContainerExitedParams
	stop     func() error     // ends Serve, and returns its error
	client   *http.ClientConn // of the session that command opened
	window   int              // guest stream receive window; 0 uses 64 KiB
	// gate, once set, keeps the guest from reading until it closes.
	gate atomic.Pointer[chan struct{}]
}

// gated is the guest's end of a connection, behind the workload's gate.
type gated struct {
	net.Conn

	gate *atomic.Pointer[chan struct{}]
}

func (g gated) Read(data []byte) (int, error) {
	count, err := g.Conn.Read(data)
	if gate := g.gate.Load(); gate != nil {
		<-*gate
	}

	return count, err //nolint:wrapcheck // as it is
}

func start(t *testing.T) *workload {
	t.Helper()

	return startOn(t, newMemory())
}

func startOn(t *testing.T, listener *memory) *workload {
	t.Helper()

	host, guest, err := shared.New()
	if err != nil {
		t.Fatal(err)
	}

	machine := &workload{ //nolint:exhaustruct_v5 // stop needs Serve to run
		listener: listener, guest: guest,
		upstream: make(chan *upstream, 1024), ended: make(chan error, 1024),
		control: make(chan *guestconn.Control, 1),
		exited:  make(chan guestv1.ContainerExitedParams, 8),
	}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error)
	config := guestconn.Config{
		Dial: machine.connectTo, Ended: func(e error) { machine.ended <- e },
		Ready:  func(control *guestconn.Control) { machine.control <- control },
		Exited: func(params guestv1.ContainerExitedParams) { machine.exited <- params },
	}

	go func() { done <- guestconn.Serve(ctx, machine.listener, host, config) }()

	machine.stop = sync.OnceValue(func() error { return <-done })

	t.Cleanup(func() {
		cancel()

		err := machine.stop()
		if err != nil {
			t.Error(err)
		}
	})

	return machine
}

func (w *workload) dial() net.Conn {
	guest, host := net.Pipe()
	w.listener.conns <- host

	return gated{guest, &w.gate}
}

// connect authenticates and starts HTTP/2, and sends no stream.
func (w *workload) connect(t *testing.T) *http.ClientConn {
	t.Helper()

	secured, err := w.guest.Connect(t.Context(), w.dial())
	if err != nil {
		t.Fatal(err)
	}

	window := w.window
	if window == 0 {
		window = 64 << 10
	}

	//nolint:exhaustruct_v5 // the fields that matter
	transport := &http.Transport{
		Protocols: h2c(),
		// The guest agent's stream window, unless the test asks for a larger one.
		HTTP2:       &http.HTTP2Config{MaxReceiveBufferPerStream: window},
		DialContext: func(context.Context, string, string) (net.Conn, error) { return secured, nil },
	}

	conn, err := transport.NewClientConn(t.Context(), "http", "host:80")
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = conn.Close() })

	return conn
}

// session is a connection whose hello was accepted.
func (w *workload) session(t *testing.T, seq string) *http.ClientConn {
	t.Helper()

	conn := w.connect(t)
	if status := hello(t, conn, `{"session_seq":`+seq+`}`); status != http.StatusOK {
		t.Fatalf("hello: %d", status)
	}

	return conn
}

// send returns the status of a request, or 0 if the stream failed.
func send(t *testing.T, conn *http.ClientConn, method, url string, body io.Reader) int {
	t.Helper()

	request, err := http.NewRequestWithContext(t.Context(), method, url, body)
	if err != nil {
		t.Fatal(err)
	}

	response, err := conn.RoundTrip(request)
	if err != nil {
		return 0
	}

	_ = response.Body.Close()

	return response.StatusCode
}

func hello(t *testing.T, conn *http.ClientConn, body string) int {
	t.Helper()

	return send(t, conn, http.MethodPost, "http://host/v1/hello", strings.NewReader(body))
}

func ended(conn *http.ClientConn) bool {
	synctest.Wait()

	return conn.Err() != nil
}

func TestStreamsThatEndASession(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		greeted     bool
		method, url string
	}{
		"CONNECT before hello": {false, http.MethodConnect, "http://model.test:443"},
		"control before hello": {false, http.MethodPost, "http://host/v1/control"},
		"GET of hello":         {false, http.MethodGet, "http://host/v1/hello"},
		"GET of control":       {true, http.MethodGet, "http://host/v1/control"},
		"an unknown path":      {true, http.MethodPost, "http://host/nothing"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				machine := start(t)

				conn := machine.connect(t)
				if test.greeted {
					hello(t, conn, `{"session_seq":1}`)
				}

				status := send(t, conn, test.method, test.url, http.NoBody)
				if status != 0 || !ended(conn) {
					t.Errorf("status %d, session open", status)
				}
			})
		})
	}
}

func TestHello(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		machine := start(t)
		first := machine.session(t, "1")

		if got := hello(t, first, `{"session_seq":2}`); got != http.StatusConflict || ended(first) {
			t.Errorf("second hello: %d", got)
		}

		second := machine.session(t, "2")

		if !ended(first) {
			t.Error("the older session is open")
		}

		// A session outlasts every deadline of its start.
		time.Sleep(time.Minute)

		if ended(second) {
			t.Fatal("the session ended by itself")
		}

		refuses(t, machine, second)
	})
}

// refuses sends hellos that the host doesn't take, and checks that the current
// session stays.
func refuses(t *testing.T, machine *workload, current *http.ClientConn) {
	t.Helper()

	stale := machine.connect(t)
	if got := hello(t, stale, `{"session_seq":2}`); got != 0 || !ended(stale) || ended(current) {
		t.Errorf("a hello that isn't newer: %d", got)
	}

	for _, body := range []string{`{}`, `{"session_seq":0}`, `{"session_seq":3,"more":1}`, `[`} {
		bad := machine.connect(t)
		if got := hello(t, bad, body); got != http.StatusBadRequest || ended(current) {
			t.Errorf("hello %s: %d", body, got)
		}
	}
}

func TestSilentGuests(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		machine := start(t)
		began := time.Now()

		// One never speaks, and one authenticates and then never says hello.
		silent := machine.dial()
		proven := machine.connect(t)

		time.Sleep(2*time.Second - time.Nanosecond)

		if ended(proven) {
			t.Error("closed before the hello deadline")
		}

		time.Sleep(time.Nanosecond)

		if !ended(proven) {
			t.Error("open without a hello")
		}

		_, err := silent.Read(make([]byte, 1))
		if !errors.Is(err, io.EOF) || time.Since(began) != 4*time.Second {
			t.Errorf("silent connection after %v: %v", time.Since(began), err)
		}

		synctest.Wait() // until the host has freed the silent connection's slot

		// Only four connections without a hello are open at once.
		for range 3 {
			_ = machine.dial()
		}

		fourth := machine.connect(t)
		began = time.Now()

		_, err = machine.dial().Read(make([]byte, 1))
		if !errors.Is(err, io.EOF) || time.Since(began) != 0 {
			t.Errorf("fifth connection after %v: %v", time.Since(began), err)
		}

		hello(t, fourth, `{"session_seq":1}`)

		_ = machine.session(t, "2")
	})
}

// offer dials count connections, apart from each other, and adds to admitted
// when Serve admitted each one that it did. An admitted connection that the
// guest closes ends at once, so no more than one waits for its hello.
func (w *workload) offer(
	t *testing.T, admitted []time.Time, count int, apart time.Duration,
) []time.Time {
	t.Helper()

	for range count {
		_ = w.dial().Close()

		synctest.Wait()

		select {
		case reason := <-w.ended:
			if !errors.Is(reason, io.EOF) {
				t.Error(reason)
			}

			admitted = append(admitted, time.Now())
		default:
		}

		time.Sleep(apart)
	}

	return admitted
}

func TestAdmissionRate(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		machine := start(t)

		admitted := machine.offer(t, nil, 30, 70*time.Millisecond)
		spread := len(admitted)

		time.Sleep(5 * time.Second)

		admitted = machine.offer(t, admitted, 30, 0)
		idle := len(admitted)

		time.Sleep(time.Second - time.Nanosecond)

		admitted = machine.offer(t, admitted, 1, time.Nanosecond)
		early := len(admitted)
		admitted = machine.offer(t, admitted, 30, 0)

		got := [...]int{spread, idle, early, len(admitted)}
		if got != [...]int{20, 30, 30, 40} {
			t.Fatalf("admitted in all, after each step: %v", got)
		}

		for i, at := range admitted[10:] {
			if at.Sub(admitted[i]) < time.Second {
				t.Errorf("eleven within %v", at.Sub(admitted[i]))
			}
		}
	})
}

// The listener on macOS holds every connection that nobody accepted yet.
func TestFullListener(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		const ready = 200

		listener := newMemory()
		listener.conns = make(chan net.Conn, ready)
		guests := make([]net.Conn, ready)

		for i := range guests {
			guest, host := net.Pipe()
			guests[i] = guest

			listener.conns <- host
		}

		began := time.Now()
		machine := startOn(t, listener)

		synctest.Wait()

		closed := 0

		for _, guest := range guests {
			// A read that's due already tells a closed pipe from an open one.
			_ = guest.SetReadDeadline(time.Now())

			_, err := guest.Read(make([]byte, 1))
			if errors.Is(err, io.EOF) {
				closed++
			}
		}

		if closed != ready-4 || time.Since(began) != 0 {
			t.Errorf("closed %d after %v", closed, time.Since(began))
		}

		time.Sleep(time.Minute)

		if len(machine.ended) != 4 {
			t.Errorf("ended %d times", len(machine.ended))
		}
	})
}

// failing is a listener whose first Accept fails.
type failing struct {
	*memory

	failed bool
}

func (f *failing) Accept() (net.Conn, error) {
	if !f.failed {
		f.failed = true

		return nil, errors.New("too many open files") //nolint:err113 // any error
	}

	return f.memory.Accept()
}

func TestFailedAccept(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		host, _, err := shared.New()
		if err != nil {
			t.Fatal(err)
		}

		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()

		listener := &failing{memory: newMemory()} //nolint:exhaustruct_v5 // not failed yet
		served := make(chan error)
		config := guestconn.Config{Ended: func(error) {}} //nolint:exhaustruct_v5 // no session

		go func() { served <- guestconn.Serve(ctx, listener, host, config) }()

		began := time.Now()
		guest, conn := net.Pipe()

		listener.conns <- conn

		if time.Since(began) != 100*time.Millisecond {
			t.Errorf("accepted again after %v", time.Since(began))
		}

		_ = guest.Close()

		cancel()

		err = <-served
		if err != nil {
			t.Error(err)
		}
	})
}

// flood is a listener that always has another connection ready.
type flood struct {
	deaf     bool // it goes on after Close, as a full queue does
	accepted atomic.Int64
	closed   atomic.Bool
}

func (f *flood) Accept() (net.Conn, error) {
	if f.closed.Load() && !f.deaf {
		return nil, net.ErrClosed
	}

	guest, host := net.Pipe()
	_ = guest.Close()

	f.accepted.Add(1)

	return host, nil
}

func (f *flood) Close() error {
	f.closed.Store(true)

	return nil
}

func (*flood) Addr() net.Addr { return &net.UnixAddr{Name: "flood", Net: "unix"} }

func TestEndDuringAFlood(t *testing.T) {
	t.Parallel()

	for name, deaf := range map[string]bool{"context": true, "listener": false} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			host, _, err := shared.New()
			if err != nil {
				t.Fatal(err)
			}

			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()

			listener := &flood{deaf: deaf} //nolint:exhaustruct_v5 // the rest starts at zero
			served := make(chan error)
			config := guestconn.Config{Ended: func(error) {}} //nolint:exhaustruct_v5 // no session

			go func() { served <- guestconn.Serve(ctx, listener, host, config) }()

			for listener.accepted.Load() < 1000 {
				runtime.Gosched()
			}

			if deaf {
				cancel()
			} else {
				_ = listener.Close()
			}

			err = <-served
			if err != nil {
				t.Error(err)
			}
		})
	}
}

// Go's error quotes the protocol names that a client offers.
func TestLongHandshakeError(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		machine := start(t)
		name := strings.Repeat("é", 127)

		var config tls.Config

		config.MinVersion, config.ServerName = tls.VersionTLS13, "host"
		config.NextProtos = slices.Repeat([]string{name}, 20)

		client := tls.Client(machine.dial(), &config)

		err := client.HandshakeContext(t.Context())
		if err == nil {
			t.Fatal("the host took unknown protocols")
		}

		reason := <-machine.ended

		under := errors.Unwrap(reason)
		if under == nil || len(under.Error()) <= 4096 || !strings.Contains(under.Error(), name) {
			t.Fatalf("underneath: %v", under)
		}

		text := reason.Error()
		if len(text) > 323 || !strings.HasSuffix(text, "...") || !utf8.ValidString(text) {
			t.Errorf("%d bytes: %q", len(text), text)
		}
	})
}

// overTCP gives Serve the host's end of a TCP connection, once Serve accepts,
// and returns the guest's end.
func (w *workload) overTCP(t *testing.T) net.Conn {
	t.Helper()

	listener, listenErr := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if listenErr != nil {
		panic(listenErr) // nilaway doesn't see that t.Fatal ends the test
	}

	defer func() { _ = listener.Close() }()

	guest, err := new(net.Dialer).DialContext(t.Context(), "tcp", listener.Addr().String())
	if err != nil {
		panic(err)
	}

	host, err := listener.Accept()
	if err != nil {
		panic(err)
	}

	w.listener.conns <- host

	return guest
}

// The refused guest's handshake succeeds on its own end, so it sends HTTP/2 at
// once. On a pipe, that write and the host's alert would block each other until
// the handshake's time limit.
func TestRefusedGuest(t *testing.T) {
	t.Parallel()

	machine := start(t)

	_, other, err := shared.New()
	if err != nil {
		t.Fatal(err)
	}

	// The right host, and another workload's certificate.
	stranger := machine.guest
	stranger.ClientCertificate, stranger.ClientKey = other.ClientCertificate, other.ClientKey

	secured, err := stranger.Connect(t.Context(), machine.overTCP(t))
	if err != nil {
		t.Fatal(err)
	}

	// The preface of HTTP/2 and empty settings. The host may have closed already.
	_, _ = io.WriteString(secured, "PRI * HTTP/2.0\r\n\r\nSM\r\n\r\n"+
		"\x00\x00\x00\x04\x00\x00\x00\x00\x00")

	reason := <-machine.ended
	if _, ok := errors.AsType[*tls.CertificateVerificationError](reason); !ok {
		t.Fatalf("ended: %v", reason)
	}

	if len(machine.control) != 0 {
		t.Fatal("ready for a refused guest")
	}

	machine.command(t) // the right guest
	<-machine.control
}

// Once a control stream has opened, no other connection takes over.
func TestChosenSession(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		machine := start(t)
		machine.control <- nil // full, so that Ready waits

		spare := machine.connect(t) // authenticated, without a hello
		first := machine.session(t, "1")
		chosen := machine.session(t, "2") // first had no control stream yet

		body, sender := io.Pipe()
		response := postExec(t, chosen, "/v1/control", "", body)

		t.Cleanup(func() { _, _ = sender.Close(), response.Body.Close() })

		// Before Ready has its Control, and after.
		early := hello(t, spare, `{"session_seq":3}`)

		<-machine.control
		synctest.Wait()

		control := <-machine.control // the chosen one's
		after := send(t, spare, http.MethodPost, "http://host/v1/control", http.NoBody)

		late, err := machine.guest.Connect(t.Context(), machine.dial())
		if err == nil {
			_, err = late.Read(make([]byte, 1))
		}

		others := early != 0 || after != 0 || err == nil || !ended(first) || ended(chosen)
		if others || control == nil || len(machine.control) != 0 {
			t.Errorf("another connection counts: %d, %d, %v", early, after, err)
		}

		superseded(t, machine, 3) // first, spare, and late
	})
}

// superseded checks that count connections ended because another one counts.
func superseded(t *testing.T, machine *workload, count int) {
	t.Helper()

	for range count {
		reason := <-machine.ended
		if !errors.Is(reason, guestconn.ErrSuperseded) {
			t.Error("ended:", reason)
		}
	}
}
