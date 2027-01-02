// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build linux

package agent

import (
	"context"
	"errors"
	"io"
	"testing"
	"testing/synctest"
	"time"
)

// Safety: an attempt that's given up is neither reported nor open to the host.
func TestAGivenUpConnectionIsGone(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		all := newConnections()

		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()

		_, err := all.dial(ctx, "example.com", 443)
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("want the attempt given up, got %v", err)
		}

		if len(all.waiting) != 0 {
			t.Errorf("the given-up connection remained queued without a report reader")
		}

		after, stop := context.WithTimeout(t.Context(), time.Second)
		defer stop()

		reported, err := all.NextConnection(after)
		if err == nil {
			t.Errorf("a given up connection was reported: %+v", reported)
		}

		_, err = all.Connection(t.Context(), "c1")
		if err == nil || len(all.open) != 0 {
			t.Errorf("a given up connection is open: %v", err)
		}
	})
}

// Safety: the host's refusal ends the attempt, and a new one has an ID of its own.
func TestARefusedConnection(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		all := newConnections()
		refused := make(chan error, 2)

		for range 2 {
			go func() {
				_, err := all.dial(t.Context(), "example.com", 80)
				refused <- err
			}()
		}

		first, err := all.NextConnection(t.Context())
		if err != nil {
			t.Fatal(err)
		}

		second, err := all.NextConnection(t.Context())
		if err != nil || second.ID == first.ID || first.Name != "example.com" || first.Port != 80 {
			t.Fatal(first, second, err)
		}

		all.CloseConnection(first.ID)
		all.CloseConnection(second.ID)
		all.CloseConnection("unknown")

		for range 2 {
			err := <-refused
			if !errors.Is(err, errRefused) {
				t.Errorf("want the connection refused, got %v", err)
			}
		}
	})
}

// program connects, ends what it sends if clean, and closes, as capture's relay does.
func connectAndClose(t *testing.T, all *connections, clean bool, done chan<- struct{}) {
	t.Helper()

	defer close(done)

	conn, err := all.dialer()(t.Context(), "example.com", 80)
	if err != nil || conn == nil {
		t.Error(err)

		return
	}

	closer, ok := conn.(interface{ CloseWrite() error })
	if clean && ok {
		_ = closer.CloseWrite()
	}

	_ = conn.Close()
}

// theEnd is what the host sees of a program that has gone, cleanly or not.
func theEnd(t *testing.T, clean bool) {
	t.Helper()

	all := newConnections()
	done := make(chan struct{})

	go connectAndClose(t, all, clean, done)

	reported, err := all.NextConnection(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	// The host's two streams.
	link, err := all.Connection(t.Context(), reported.ID)
	if err != nil {
		t.Fatal(err)
	}

	_, err = all.Connection(t.Context(), reported.ID)
	if err != nil {
		t.Fatal(err)
	}

	<-link.Done

	synctest.Wait()

	_, err = link.Sent.Read(make([]byte, 1))
	if clean != errors.Is(err, io.EOF) {
		t.Errorf("clean %v: the host got %v", clean, err)
	}

	if len(all.open) != 0 {
		t.Errorf("clean %v: the connection stays", clean)
	}

	<-done
}

// Safety: what ends cleanly leaves nothing behind, and a program's end that wasn't clean is never taken for one.
func TestTheEndOfAProgram(t *testing.T) {
	t.Parallel()

	for _, clean := range []bool{true, false} {
		synctest.Test(t, func(t *testing.T) { theEnd(t, clean) })
	}
}
