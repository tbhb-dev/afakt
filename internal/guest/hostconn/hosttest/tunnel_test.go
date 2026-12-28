// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package hosttest_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/inbound/guestconn"
	"go.tbhb.dev/afakt/internal/guest/hostconn"
	shared "go.tbhb.dev/afakt/internal/support/guestconn"
)

var _ error = syscall.Errno(0)

func loopback(t *testing.T) *net.TCPListener {
	t.Helper()

	//nolint:exhaustruct_v5 // ephemeral port
	listener, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		panic(err)
	}

	t.Cleanup(func() { _ = listener.Close() })

	return listener
}

// dialFunc is a function that connects a tunnel, as a [guestconn.Dialer].
type dialFunc func(ctx context.Context, name string, port uint16) (guestconn.Conn, error)

func (d dialFunc) Dial(ctx context.Context, name string, port uint16) (interface {
	net.Conn
	CloseWrite() error
}, error,
) {
	return d(ctx, name, port)
}

// Both the guest session and the destination use real sockets.
func tunnelSession(
	t *testing.T, changes ...func(*guestconn.Config),
) (*hostconn.Session, *net.TCPListener) {
	t.Helper()

	host, guest, err := shared.New()
	if err != nil {
		t.Fatal(err)
	}

	listener, destination := loopback(t), loopback(t)
	ctx, cancel := context.WithCancel(t.Context())
	served := make(chan error, 1)
	config := guestconn.Config{ //nolint:exhaustruct_v5 // no calls or notifications
		Ready: func(*guestconn.Control) {}, Ended: func(error) {},
		Dial: dialFunc(func(_ context.Context, name string, _ uint16) (guestconn.Conn, error) {
			if name == "down.test" {
				return nil, net.ErrClosed
			}

			//nolint:errcheck,forcetypeassert // TCP listener
			conn, err := net.DialTCP("tcp4", nil, destination.Addr().(*net.TCPAddr))
			if err == nil && name == "blocked.test" {
				_ = conn.SetWriteBuffer(4096)
			}

			return conn, err //nolint:wrapcheck // test dialer
		}),
	}

	for _, change := range changes {
		change(&config)
	}

	go func() { served <- guestconn.Serve(ctx, listener, host, config) }()

	t.Cleanup(func() {
		cancel()

		err := <-served
		if err != nil {
			t.Error(err)
		}
	})

	session, err := hostconn.Connect(ctx, hostconn.Config{
		Guest: guest, SequenceFile: filepath.Join(t.TempDir(), "sequence"),
		Dial: func(ctx context.Context) (net.Conn, error) {
			var dialer net.Dialer

			return dialer.DialContext(ctx, "tcp", listener.Addr().String())
		},
	})
	if err != nil || session == nil {
		panic(err) // nilaway does not see that t.Fatal ends the test
	}

	t.Cleanup(func() { _ = session.Close() })

	return session, destination
}

func dial(
	t *testing.T, sess *hostconn.Session, dst *net.TCPListener, name string,
) (*hostconn.Tunnel, *net.TCPConn) {
	t.Helper()

	conn, err := sess.Dial(t.Context(), name, 443)
	if err != nil || conn == nil {
		panic(err)
	}

	_ = dst.SetDeadline(time.Now().Add(5 * time.Second))

	peer, err := dst.AcceptTCP()
	if err != nil || peer == nil {
		panic(err)
	}

	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	_ = peer.SetDeadline(time.Now().Add(5 * time.Second))

	t.Cleanup(func() { _, _ = conn.Close(), peer.Close() })

	return conn, peer
}

func TestTunnelRefusalsAndReset(t *testing.T) {
	t.Parallel()

	session, destination := tunnelSession(t)
	refused := func(name string, port uint16, status int) {
		t.Helper()

		var refusal *hostconn.TunnelError

		_, err := session.Dial(t.Context(), name, port)
		if !errors.As(err, &refusal) || refusal.StatusCode != status {
			t.Errorf("want refusal %d, got %v", status, err)
		}
	}

	refused("test.example", 0, http.StatusBadRequest)
	refused("down.test", 443, http.StatusBadGateway)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err := session.Dial(ctx, "down.test", 443)
	if !errors.Is(err, context.Canceled) {
		t.Errorf("canceled dial: %v", err)
	}

	first, peer := dial(t, session, destination, "test.example")
	last := first

	for range 63 {
		last, _ = dial(t, session, destination, "test.example")
	}

	refused("test.example", 443, http.StatusServiceUnavailable)

	_ = peer.SetLinger(0)
	_ = peer.Close()

	_, err = first.Read(make([]byte, 1))
	if err == nil || errors.Is(err, io.EOF) {
		t.Errorf("reset: %v", err)
	}

	_ = session.Close()

	_, err = last.Read(make([]byte, 1))
	if err == nil || errors.Is(err, io.EOF) {
		t.Errorf("lost session: %v", err)
	}
}

func TestTunnelDialAfterClose(t *testing.T) {
	t.Parallel()

	session, _ := tunnelSession(t)
	_ = session.Close()

	conn, err := session.Dial(t.Context(), "test.example", 443)
	if err == nil || conn != nil {
		t.Errorf("dial on a closed session: %v, %v", conn, err)
	}
}

func TestTunnelDeadlines(t *testing.T) {
	t.Parallel()

	session, destination := tunnelSession(t)
	conn, peer := dial(t, session, destination, "blocked.test")
	_ = peer.SetReadBuffer(4096)
	_ = conn.SetDeadline(time.Now().Add(50 * time.Millisecond))

	_, err := conn.Read(make([]byte, 1))
	if !errors.Is(err, os.ErrDeadlineExceeded) {
		t.Errorf("read deadline: %v", err)
	}

	payload := make([]byte, 1<<20)
	_ = conn.SetDeadline(time.Now().Add(50 * time.Millisecond))

	// The first write waits for the deadline, the next finds it expired.
	for range 2 {
		_, err = conn.Write(payload)
		if !errors.Is(err, os.ErrDeadlineExceeded) {
			t.Errorf("write deadline: %v", err)
		}
	}

	_ = conn.SetDeadline(time.Time{})
	pending := make(chan error, 2)

	go func() { _, err := conn.Read(make([]byte, 1)); pending <- err }()
	go func() { _, err := conn.Write(payload); pending <- err }()

	time.Sleep(10 * time.Millisecond)

	_ = conn.Close()

	for range 2 {
		if !errors.Is(<-pending, net.ErrClosed) {
			t.Error("operation did not return net.ErrClosed")
		}
	}
}

func TestTunnelChurn(t *testing.T) {
	t.Parallel()

	session, destination := tunnelSession(t)
	exchange := func() {
		conn, peer := dial(t, session, destination, "test.example")
		defer func() { _, _ = conn.Close(), peer.Close() }()

		_ = peer.CloseWrite()

		_, err := io.ReadAll(conn)
		if err != nil {
			t.Error(err)
		}
	}

	for range 500 {
		exchange()
	}

	time.Sleep(time.Second) // a new window for the host's header limit

	var group sync.WaitGroup
	for range 16 {
		group.Go(exchange)
	}

	group.Wait()
}

type slowReader struct{ io.Reader }

func (s slowReader) Read(p []byte) (int, error) {
	time.Sleep(time.Millisecond)

	return s.Reader.Read(p[:min(len(p), 4096)]) //nolint:wrapcheck // test reader
}

func TestTunnelCloseDelivers(t *testing.T) {
	t.Parallel()

	for name, mode := range map[string]struct{ half, slow bool }{
		"close": {false, false}, "half-close": {true, false},
		"slow": {false, true}, "half-close-slow": {true, true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			session, destination := tunnelSession(t)
			payload := bytes.Repeat([]byte("abcdefgh"), 100*1024/8)

			for range 100 {
				conn, peer := dial(t, session, destination, "test.example")
				checkUpload(t, conn, peer, payload, mode.half, mode.slow)
			}
		})
	}
}

func checkUpload(
	t *testing.T, conn *hostconn.Tunnel, peer *net.TCPConn, data []byte, half, slow bool,
) {
	t.Helper()

	defer func() { _ = peer.Close() }()

	written, err := conn.Write(data)
	if half {
		err = errors.Join(err, conn.CloseWrite())
	}

	err = errors.Join(err, conn.Close())
	if err != nil || written != len(data) {
		t.Fatalf("write %d bytes: %v", written, err)
	}

	// The peer starts reading only after Close returns.
	var reader io.Reader = peer
	if slow {
		reader = slowReader{peer}
	}

	got, err := io.ReadAll(reader)
	if err != nil || !bytes.Equal(got, data) {
		t.Fatalf("received %d of %d bytes: %v", len(got), len(data), err)
	}

	// The response exceeds the stream window and must be drained.
	_, err = peer.Write(data)
	if err != nil {
		t.Fatal(err)
	}
}

func TestTunnelCutOffResets(t *testing.T) {
	t.Parallel()

	session, destination := tunnelSession(t)
	conn, peer := dial(t, session, destination, "test.example")

	_, err := conn.Write(make([]byte, 100<<10))
	if err != nil {
		t.Fatal(err)
	}

	_ = session.Close() // the upload hasn't ended

	got, err := io.ReadAll(peer)
	if !errors.Is(err, syscall.ECONNRESET) {
		t.Fatalf("cut-off upload: %d bytes, want reset, got %v", len(got), err)
	}
}
