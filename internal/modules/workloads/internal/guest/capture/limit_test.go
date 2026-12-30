// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package capture_test

import (
	"context"
	"errors"
	"net/netip"
	"testing"
	"testing/synctest"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/guest/capture"
)

// nop is a connection that goes nowhere.
type nop struct{ capture.Conn }

func (nop) Close() error { return nil }

// limited returns a limited dial function whose dials end with what result
// points to.
func limited(result *error) func(*testing.T, error) capture.Conn {
	dial := capture.Limit(func(context.Context, string, uint16) (capture.Conn, error) {
		if *result != nil {
			return nil, *result
		}

		return nop{Conn: nil}, nil
	})

	return func(t *testing.T, want error) capture.Conn {
		t.Helper()

		conn, err := dial(t.Context(), model, 443)
		if !errors.Is(err, want) || (err != nil) != (conn == nil) {
			t.Fatalf("after %s: got %v, %v, want %v", time.Now().Format("05.000"), conn, err, want)
		}

		return conn
	}
}

func TestOpenLimit(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		var result error

		dial := limited(&result)

		conns := make([]capture.Conn, 64)
		for i := range conns {
			conns[i] = dial(t, nil)
		}

		time.Sleep(time.Second)
		dial(t, capture.ErrLimit)

		// The second call of Close frees nothing.
		for range 2 {
			err := conns[0].Close()
			if err != nil {
				t.Fatal(err)
			}
		}

		dial(t, nil)
		dial(t, capture.ErrLimit)
	})
}

func TestRateLimit(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		var result error

		dial := limited(&result)
		closed := func() { _ = dial(t, nil).Close() }

		closed()
		time.Sleep(time.Second / 2)

		for range 63 {
			closed()
		}

		time.Sleep(time.Second/2 - time.Millisecond)
		dial(t, capture.ErrLimit)

		// A second after the first one, and only that one's place is free.
		time.Sleep(time.Millisecond)
		closed()
		dial(t, capture.ErrLimit)
	})
}

func TestFailedDials(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		result := errRefused
		dial := limited(&result)

		// More than can be open at once, in two seconds.
		for range 2 {
			for range 64 {
				dial(t, errRefused)
			}

			dial(t, capture.ErrLimit)
			time.Sleep(time.Second)
		}

		result = nil

		dial(t, nil)
	})
}

func TestServeAtCapacity(t *testing.T) {
	t.Parallel()

	const capacity = 1024

	dialing := make(chan struct{})
	dial := func(ctx context.Context, _ string, _ uint16) (capture.Conn, error) {
		dialing <- struct{}{}

		<-ctx.Done()

		return nil, errRefused
	}
	table := names{netip.MustParseAddr("127.0.0.1"): model}
	destination := serve(t, "127.0.0.1", table, dial)

	for range capacity {
		connect(t, destination)
		<-dialing
	}

	// Each gets its reset while all the others are still open.
	wantReset(t, destination)
	wantReset(t, destination)
}
