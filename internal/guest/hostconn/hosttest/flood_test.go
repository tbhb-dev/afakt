// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package hosttest_test

import (
	"context"
	"io"
	"net"
	"net/netip"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/adapter/inbound/guestconn"
	"go.tbhb.dev/afakt/internal/guest/capture"
)

const (
	greeting = "hello"
	total    = 2000
)

// oneName gives each address the same name.
type oneName struct{}

func (oneName) Name(netip.Addr) (string, bool) { return "llm.afakt.internal", true }

// greeter greets each connection and closes it, which ends its tunnel.
func greeter(t *testing.T) string {
	t.Helper()

	listener := loopback(t)

	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}

			_, _ = io.WriteString(conn, greeting)
			_ = conn.Close()
		}
	}()

	return listener.Addr().String()
}

// captured serves the capture on a loopback address, with the session's tunnels
// behind it, and returns the address.
func captured(t *testing.T, dial capture.DialFunc) string {
	t.Helper()

	listener := loopback(t)
	done := make(chan struct{})
	ctx, cancel := context.WithCancel(t.Context())

	go func() {
		defer close(done)

		capture.Serve(ctx, listener, oneName{}, dial)
	}()

	t.Cleanup(func() {
		cancel()
		<-done
	})

	return listener.Addr().String()
}

// greeted reports whether a connection to address gets the greeting.
func greeted(ctx context.Context, address string) bool {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	conn, err := new(net.Dialer).DialContext(ctx, "tcp", address)
	if err != nil {
		return false
	}

	defer func() { _ = conn.Close() }()

	_ = conn.SetDeadline(time.Now().Add(30 * time.Second))

	got, err := io.ReadAll(conn)

	return err == nil && string(got) == greeting
}

// flood opens total connections to address at once. It sends how many of them
// got the greeting, once all have ended.
func flood(t *testing.T, address string, total int) <-chan int {
	t.Helper()

	var (
		group  sync.WaitGroup
		served atomic.Int64
	)

	for range total {
		group.Go(func() {
			if greeted(t.Context(), address) {
				served.Add(1)
			}
		})
	}

	done := make(chan int, 1)

	go func() {
		group.Wait()

		done <- int(served.Load())
	}()

	return done
}

// awaitGreeting connects until a connection gets the greeting.
func awaitGreeting(t *testing.T, address string) {
	t.Helper()

	deadline := time.Now().Add(10 * time.Second)
	for !greeted(t.Context(), address) {
		if time.Now().After(deadline) {
			t.Fatal("no connection after the flood")
		}

		<-time.After(100 * time.Millisecond)
	}
}

// A program that opens connections as fast as it can doesn't end the session,
// and the host's calls still get their answers.
func TestFlood(t *testing.T) {
	t.Parallel()

	destination := greeter(t)
	ready, ended := make(chan *guestconn.Control, 1), make(chan error, 8)
	session := connected(t, guestconn.Config{ //nolint:exhaustruct_v5 // no container
		Ready: func(control *guestconn.Control) { ready <- control },
		Ended: func(reason error) { ended <- reason },
		Dial: func(ctx context.Context, _ string, _ uint16) (guestconn.Conn, error) {
			var dialer net.Dialer

			conn, err := dialer.DialContext(ctx, "tcp", destination)
			tcp, _ := conn.(*net.TCPConn)

			return tcp, err //nolint:wrapcheck // test dialer
		},
	})

	go func() { _ = session.Serve(t.Context(), calls()) }()

	control := <-ready
	healthy := func() {
		t.Helper()

		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		defer cancel()

		err := control.Call(ctx, "health", guestv1.HealthParams{UnderscoreMeta: nil}, nil)
		if err != nil {
			t.Fatalf("health: %v", err)
		}
	}
	address := captured(t, capture.Limit(
		func(ctx context.Context, name string, port uint16) (capture.Conn, error) {
			tunnel, err := session.Dial(ctx, name, port)
			if err != nil {
				return nil, err //nolint:wrapcheck // test dialer
			}

			return tunnel, nil
		},
	))
	flooded := flood(t, address, total)

	for running := true; running; {
		healthy()

		select {
		case served := <-flooded:
			running = false

			if served == 0 || served == total {
				t.Errorf("%d of %d connections reached the host", served, total)
			}
		case <-time.After(10 * time.Millisecond):
		}
	}

	// The limit lets a new one through within a second.
	awaitGreeting(t, address)
	healthy()

	if len(ended) != 0 {
		t.Fatalf("the session ended: %v", <-ended)
	}
}
