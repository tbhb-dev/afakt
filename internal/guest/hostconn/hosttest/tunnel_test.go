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

	listener, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)}) //nolint:exhaustruct_v5 // ephemeral port
	if err != nil {
		panic(err)
	}

	t.Cleanup(func() { _ = listener.Close() })

	return listener
}

// Both the guest session and the destination use real sockets.
func tunnelSession(t *testing.T) (*hostconn.Session, *net.TCPListener) {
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
		Dial: func(ctx context.Context, name string, _ uint16) (guestconn.Conn, error) {
			switch name {
			case "down.test":
				return nil, net.ErrClosed
			case "wait.test":
				<-ctx.Done()

				return nil, context.Cause(ctx)
			}

			conn, err := net.DialTCP("tcp4", nil, destination.Addr().(*net.TCPAddr)) //nolint:forcetypeassert // TCP listener
			if err == nil && name == "blocked.test" {
				_ = conn.SetWriteBuffer(4096)
			}

			return conn, err
		},
	}

	go func() { served <- guestconn.Serve(ctx, listener, host, config) }()
	t.Cleanup(func() {
		cancel()
		if err := <-served; err != nil {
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

func openTunnel(t *testing.T, session *hostconn.Session, destination *net.TCPListener, name string) (*hostconn.Tunnel, *net.TCPConn) {
	t.Helper()

	conn, err := session.Dial(t.Context(), name, 443)
	if err != nil || conn == nil {
		panic(err)
	}

	_ = destination.SetDeadline(time.Now().Add(5 * time.Second))
	peer, err := destination.AcceptTCP()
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
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()

	if _, err := session.Dial(ctx, "wait.test", 443); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("dial deadline: %v", err)
	}

	first, peer := openTunnel(t, session, destination, "test.example")
	last := first
	for range 63 {
		last, _ = openTunnel(t, session, destination, "test.example")
	}

	refused("test.example", 443, http.StatusServiceUnavailable)
	_ = peer.SetLinger(0)
	_ = peer.Close()

	_, err := first.Read(make([]byte, 1))
	if err == nil || errors.Is(err, io.EOF) {
		t.Errorf("reset: %v", err)
	}

	_ = session.Close()
	_, err = last.Read(make([]byte, 1))
	if err == nil || errors.Is(err, io.EOF) {
		t.Errorf("lost session: %v", err)
	}
}

func TestTunnelDeadlines(t *testing.T) {
	t.Parallel()

	session, destination := tunnelSession(t)
	conn, peer := openTunnel(t, session, destination, "blocked.test")
	_ = peer.SetReadBuffer(4096)
	_ = conn.SetDeadline(time.Now().Add(50 * time.Millisecond))

	if _, err := conn.Read(make([]byte, 1)); !errors.Is(err, os.ErrDeadlineExceeded) {
		t.Errorf("read deadline: %v", err)
	}

	payload := make([]byte, 1<<20)
	_ = conn.SetDeadline(time.Now().Add(50 * time.Millisecond))
	if _, err := conn.Write(payload); !errors.Is(err, os.ErrDeadlineExceeded) {
		t.Errorf("write deadline: %v", err)
	}

	if _, err := conn.Write(payload); !errors.Is(err, os.ErrDeadlineExceeded) {
		t.Errorf("expired deadline: %v", err)
	}

	_ = conn.SetDeadline(time.Time{})
	pending := make(chan error, 2)

	go func() { _, err := conn.Read(make([]byte, 1)); pending <- err }()
	go func() { _, err := conn.Write(payload); pending <- err }()

	time.Sleep(10 * time.Millisecond)
	if len(pending) != 0 {
		t.Fatal("an operation finished before Close")
	}

	_ = conn.Close()
	for range 2 {
		if err := <-pending; !errors.Is(err, net.ErrClosed) {
			t.Errorf("operation after close: %v", err)
		}
	}
}

func TestTunnelChurn(t *testing.T) {
	t.Parallel()

	session, destination := tunnelSession(t)
	exchange := func() {
		conn, peer := openTunnel(t, session, destination, "test.example")
		defer func() { _, _ = conn.Close(), peer.Close() }()

		_ = peer.CloseWrite()
		if _, err := io.ReadAll(conn); err != nil {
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
		"close": {false, false}, "half-close": {true, false}, "slow": {false, true}, "half-close-slow": {true, true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			session, destination := tunnelSession(t)
			payload := bytes.Repeat([]byte("abcdefgh"), 100*1024/8)
			for range 100 {
				conn, peer := openTunnel(t, session, destination, "test.example")
				n, err := conn.Write(payload)
				if mode.half {
					err = errors.Join(err, conn.CloseWrite())
				}

				if err = errors.Join(err, conn.Close()); err != nil || n != len(payload) {
					t.Fatalf("write %d bytes: %v", n, err)
				}

				// The peer starts reading only after Close returns.
				var reader io.Reader = peer
				if mode.slow {
					reader = slowReader{peer}
				}

				got, err := io.ReadAll(reader)
				if err != nil || !bytes.Equal(got, payload) {
					t.Fatalf("received %d of %d bytes: %v", len(got), len(payload), err)
				}

				// The response exceeds the stream window and must be drained.
				if _, err := peer.Write(payload); err != nil {
					t.Fatal(err)
				}

				_ = peer.Close()
			}

			t.Logf("100 uploads of %d bytes received whole", len(payload))
		})
	}
}

func TestTunnelCutOffResets(t *testing.T) {
	t.Parallel()

	session, destination := tunnelSession(t)
	conn, peer := openTunnel(t, session, destination, "test.example")

	if _, err := conn.Write(make([]byte, 100<<10)); err != nil {
		t.Fatal(err)
	}

	_ = session.Close() // the upload hasn't ended
	got, err := io.ReadAll(peer)
	if !errors.Is(err, syscall.ECONNRESET) {
		t.Fatalf("cut-off upload: %d bytes, want reset, got %v", len(got), err)
	}

	t.Logf("cut-off upload: %d bytes, reset", len(got))
}
