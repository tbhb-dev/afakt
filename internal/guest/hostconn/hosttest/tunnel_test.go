// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package hosttest_test

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/inbound/guestconn"
	"go.tbhb.dev/afakt/internal/guest/hostconn"
	shared "go.tbhb.dev/afakt/internal/support/guestconn"
)

// upstream lets the test independently end each direction.
type upstream struct {
	net.Conn

	send net.Conn
}

func (u *upstream) Write(p []byte) (int, error) {
	return u.send.Write(p) //nolint:wrapcheck // fake
}

func (u *upstream) CloseWrite() error { return u.send.Close() } //nolint:wrapcheck // fake

func (u *upstream) SetWriteDeadline(at time.Time) error {
	return u.send.SetWriteDeadline(at) //nolint:wrapcheck // fake
}

func (u *upstream) Close() error {
	_ = u.send.Close()

	return u.Conn.Close() //nolint:wrapcheck // fake
}

func tunnelSession(t *testing.T, dial guestconn.Dial) *hostconn.Session {
	t.Helper()

	host, guest, err := shared.New()
	if err != nil {
		t.Fatal(err)
	}

	closed := make(chan struct{})
	listener := &memory{make(chan net.Conn), closed, sync.OnceFunc(func() { close(closed) })}
	ctx, cancel := context.WithCancel(t.Context())
	served := make(chan error, 1)
	config := guestconn.Config{ //nolint:exhaustruct_v5 // no calls or notifications
		Dial: dial, Ready: func(*guestconn.Control) {}, Ended: func(error) {},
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
		Dial: func(context.Context) (net.Conn, error) {
			near, far := net.Pipe()
			listener.conns <- far

			return near, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = session.Close() })

	return session
}

func pair() (*upstream, *upstream) {
	read, send := net.Pipe()
	write, recv := net.Pipe()

	return &upstream{read, write}, &upstream{recv, send}
}

func openTunnel(t *testing.T, session *hostconn.Session) *hostconn.Tunnel {
	t.Helper()

	conn, err := session.Dial("test.example", 443)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = conn.Close() })

	return conn
}

func TestTunnelRefusalsAndReset(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		peers := make(chan *upstream, 64)
		dial := func(_ context.Context, name string, _ uint16) (guestconn.Conn, error) {
			if name == "down.test" {
				return nil, net.ErrClosed
			}

			_, far := pair()
			peers <- far

			return far, nil
		}
		session := tunnelSession(t, dial)
		refused := func(name string, port uint16, status int) {
			t.Helper()

			var refusal *hostconn.TunnelError

			_, err := session.Dial(name, port)
			if !errors.As(err, &refusal) || refusal.StatusCode != status {
				t.Errorf("want refusal %d, got %v", status, err)
			}
		}

		refused("test.example", 0, http.StatusBadRequest)
		refused("down.test", 443, http.StatusBadGateway)

		first := openTunnel(t, session)

		for range 63 {
			openTunnel(t, session)
		}

		refused("test.example", 443, http.StatusServiceUnavailable)

		_ = (<-peers).Conn.Close()

		_, err := first.Read(make([]byte, 1))
		if err == nil || errors.Is(err, io.EOF) {
			t.Errorf("reset: %v", err)
		}

		synctest.Wait()

		last := openTunnel(t, session)
		// Closing the session while the last read is pending must not yield EOF.
		_ = session.Close()

		_, err = last.Read(make([]byte, 1))
		if err == nil || errors.Is(err, io.EOF) {
			t.Errorf("lost session: %v", err)
		}
	})
}

func TestTunnelDeadlines(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		near, far := pair()
		defer func() { _ = near.Close() }()

		session := tunnelSession(t, func(context.Context, string, uint16) (guestconn.Conn, error) {
			return far, nil
		})
		conn := openTunnel(t, session)
		_ = conn.SetDeadline(time.Now().Add(time.Second))

		_, err := conn.Read(make([]byte, 1))
		if !errors.Is(err, os.ErrDeadlineExceeded) {
			t.Errorf("read deadline: %v", err)
		}

		_ = conn.SetDeadline(time.Now().Add(time.Second))

		_, err = conn.Write(make([]byte, 1<<20))
		if !errors.Is(err, os.ErrDeadlineExceeded) {
			t.Errorf("write deadline: %v", err)
		}

		_ = conn.SetDeadline(time.Time{})
		pending := make(chan error, 2)

		go func() { _, err := conn.Read(make([]byte, 1)); pending <- err }()
		go func() { _, err := conn.Write(make([]byte, 1<<20)); pending <- err }()

		synctest.Wait()

		_ = conn.Close()

		for range 2 {
			err := <-pending
			if err == nil {
				t.Error("operation succeeded after close")
			}
		}
	})
}

func TestTunnelChurn(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		dial := func(_ context.Context, name string, _ uint16) (guestconn.Conn, error) {
			near, far := pair()
			if name == "first.test" {
				_ = near.Close()

				return far, nil
			}

			go func() {
				defer func() { _ = near.Close() }()

				_, _ = io.Copy(near, near)
			}()

			return far, nil
		}
		session := tunnelSession(t, dial)

		for range 500 {
			exchange(t, session, "first.test", "")
		}

		time.Sleep(time.Second) // a new window for the host's header limit

		var group sync.WaitGroup
		for range 16 {
			group.Go(func() { exchange(t, session, "first.test", "") })
		}

		group.Wait()

		exchange(t, session, "test.example", "test")
	})
}

func exchange(t *testing.T, session *hostconn.Session, name, want string) {
	t.Helper()

	conn, err := session.Dial(name, 443)
	if err != nil {
		t.Error(err)

		return
	}
	defer func() { _ = conn.Close() }()

	if want != "" {
		_, err = conn.Write([]byte(want))
		err = errors.Join(err, conn.CloseWrite())
	}

	if err != nil {
		t.Errorf("send: %v", err)

		return
	}

	answer, err := io.ReadAll(conn)
	if err != nil || string(answer) != want {
		t.Errorf("response %q: %v", answer, err)
	}
}
