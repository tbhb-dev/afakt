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
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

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
	listener net.Listener
	dial     func() net.Conn // a new connection, as the guest opens it
	guest    shared.Guest
	upstream chan *upstream // what each tunnel was connected to
	ended    chan error
	control  chan *guestconn.Control
	exited   chan guestv1.ContainerExitedParams
	stop     func() error // ends Serve, and returns its error
}

// start runs Serve on a listener in memory.
func start(t *testing.T) *workload {
	t.Helper()

	listener := newMemory()

	return serveWorkload(t, listener, func() net.Conn {
		guest, host := net.Pipe()
		listener.conns <- host

		return guest
	})
}

func serveWorkload(t *testing.T, listener net.Listener, dial func() net.Conn) *workload {
	t.Helper()

	host, guest, err := shared.New()
	if err != nil {
		t.Fatal(err)
	}

	machine := &workload{ //nolint:exhaustruct_v5 // stop needs Serve to run
		listener: listener, dial: dial, guest: guest,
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

// connect authenticates and starts HTTP/2, and sends no stream.
func (w *workload) connect(t *testing.T) *http.ClientConn {
	t.Helper()

	secured, err := w.guest.Connect(t.Context(), w.dial())
	if err != nil {
		t.Fatal(err)
	}

	//nolint:exhaustruct_v5 // the fields that matter
	transport := &http.Transport{
		Protocols: h2c(),
		// The guest agent's stream window.
		HTTP2:       &http.HTTP2Config{MaxReceiveBufferPerStream: 64 << 10},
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

		// Only four connections without a hello are open at once.
		for range 4 {
			_ = machine.dial()
		}

		began = time.Now()
		_ = machine.session(t, "1")

		if time.Since(began) != 4*time.Second {
			t.Errorf("the fifth connection waited %v", time.Since(began))
		}
	})
}

// opening is what HTTP/2 starts with: the preface and empty settings.
const opening = "PRI * HTTP/2.0\r\n\r\nSM\r\n\r\n" + "\x00\x00\x00\x04\x00\x00\x00\x00\x00"

// announced tells when Serve first asks for a connection. A TCP guest that
// dials before that spends its handshake's time limit while Serve still starts.
type announced struct {
	net.Listener

	accepting func()
}

func (a announced) Accept() (net.Conn, error) {
	a.accepting()

	return a.Listener.Accept() //nolint:wrapcheck // as the listener says it
}

// The refused guest's handshake succeeds on its own end, so it sends HTTP/2 at
// once. This needs TCP: on a pipe, the host's alert and that write block each
// other until the handshake's time limit.
func TestRefusedGuest(t *testing.T) {
	t.Parallel()

	listener, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	accepting := make(chan struct{})
	served := announced{listener, sync.OnceFunc(func() { close(accepting) })}
	machine := serveWorkload(t, served, func() net.Conn {
		conn, err := new(net.Dialer).DialContext(t.Context(), "tcp", listener.Addr().String())
		if err != nil {
			panic(err) // nilaway doesn't see that t.Fatal ends the test
		}

		t.Cleanup(func() { _ = conn.Close() })

		return conn
	})

	_, other, err := shared.New()
	if err != nil {
		t.Fatal(err)
	}

	<-accepting

	// The right host, and another workload's certificate.
	stranger := machine.guest
	stranger.ClientCertificate, stranger.ClientKey = other.ClientCertificate, other.ClientKey

	secured, err := stranger.Connect(t.Context(), machine.dial())
	if err != nil {
		t.Fatal(err)
	}

	// The host may have closed already.
	_, _ = io.WriteString(secured, opening)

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
