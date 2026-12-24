// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package hosttest_test

import (
	"context"
	"io"
	"net"
	"net/netip"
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

// greet greets each connection and closes it, which ends its tunnel.
func greet(listener net.Listener) {
	for {
		conn, err := listener.Accept()
		if err != nil {
			return
		}

		_, _ = io.WriteString(conn, greeting)
		_ = conn.Close()
	}
}

// greeted reports whether a connection to address gets the greeting.
func greeted(ctx context.Context, address string) bool {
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
func flood(ctx context.Context, address string) <-chan int {
	results, count := make(chan bool), make(chan int, 1)

	for range total {
		go func() { results <- greeted(ctx, address) }()
	}

	go func() {
		served := 0

		for range total {
			if <-results {
				served++
			}
		}

		count <- served
	}()

	return count
}

// A program that opens connections as fast as it can doesn't end the session,
// and the host's calls still get their answers.
//
//nolint:paralleltest // the load would hold up the timing of other tests
func TestFlood(t *testing.T) {
	ready, ended := make(chan *guestconn.Control, 1), make(chan error, 8)
	session, destination := tunnelSession(t, func(config *guestconn.Config) {
		config.Ready = func(control *guestconn.Control) { ready <- control }
		config.Ended = func(reason error) { ended <- reason }
	})
	listener := loopback(t) // stands for the capture's own

	go greet(destination)
	go func() { _ = session.Serve(t.Context(), calls()) }()
	go capture.Serve(t.Context(), listener, oneName{}, capture.Limit(
		func(ctx context.Context, name string, port uint16) (capture.Conn, error) {
			tunnel, err := session.Dial(ctx, name, port)
			if err != nil {
				return nil, err //nolint:wrapcheck // test dialer
			}

			return tunnel, nil
		},
	))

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
	address := listener.Addr().String()
	flooded := flood(t.Context(), address)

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

	<-time.After(time.Second) // the limit counts the dials of the last second

	if !greeted(t.Context(), address) {
		t.Error("no connection after the flood")
	}

	healthy()

	if len(ended) != 0 {
		t.Fatalf("the session ended: %v", <-ended)
	}
}
