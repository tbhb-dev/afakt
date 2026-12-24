// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build darwin || linux

package vmprovider //nolint:testpackage // Exercise the private wait for a guest.

import (
	"context"
	"errors"
	"io"
	"testing"
	"testing/synctest"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/control"
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/guest/rpc"
)

// reply is what a question gets after a time, unless the wait ends first.
type reply struct {
	after time.Duration
	err   error
}

type awaitCase struct {
	replies []reply // The last one repeats.
	ended   bool    // The supervisor is gone.
	cancel  time.Duration
	want    error
	took    time.Duration
}

func TestAwait(t *testing.T) {
	t.Parallel()

	const (
		limit = time.Minute
		drop  = 10 * time.Second // A supervisor's limit for a guest that's silent.
	)

	unheard := errors.Join(workload.ErrStopped, errUnheard)

	for name, test := range map[string]awaitCase{
		"no answer":         {[]reply{{2 * limit, nil}}, false, 0, errSilent, limit + askAgain},
		"just inside":       {[]reply{{limit - 1, nil}}, false, 0, nil, limit - 1},
		"busy":              {[]reply{{0, errCut}}, false, 0, nil, askAgain},
		"dropped":           {[]reply{{drop, errCut}}, false, 0, errSilent, limit + askAgain},
		"dropped, answers":  {[]reply{{drop, errCut}, {0, nil}}, false, 0, nil, drop + askAgain},
		"no socket":         {[]reply{{0, unheard}}, false, 0, errSilent, limit + askAgain},
		"socket comes back": {[]reply{{0, unheard}, {0, nil}}, false, 0, nil, askAgain},
		"supervisor gone":   {[]reply{{0, unheard}}, true, 0, workload.ErrStopped, 0},
		"interrupted": {
			[]reply{{2 * limit, nil}}, false, time.Second, context.Canceled, time.Second + askAgain,
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) { t.Helper(); test.check(t, limit) })
		})
	}
}

func (test awaitCase) check(t *testing.T, limit time.Duration) {
	t.Helper()

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	if test.cancel > 0 {
		time.AfterFunc(test.cancel, cancel)
	}

	handle := new(guest)

	handle.done = make(chan struct{})
	if test.ended {
		close(handle.done)
	}

	replies, start := test.replies, time.Now()

	err := handle.answers(ctx, limit, func(wait context.Context) error {
		next := replies[0]
		if len(replies) > 1 {
			replies = replies[1:]
		}

		select {
		case <-time.After(next.after):
			return next.err
		case <-wait.Done():
			return errCut // The end of the wait closes the connection.
		}
	})

	took := time.Since(start)
	if !errors.Is(err, test.want) || took > test.took || took < test.took-askAgain {
		t.Fatalf("%v after %v, want %v after %v", err, took, test.want, test.took)
	}
}

// Await gives up on a guest that takes the question and says nothing, leaves its
// workload running, and sees the answer once there's one.
func TestAwaitAsks(t *testing.T) {
	t.Parallel()

	handle, listener, _ := followed(t)

	// Nobody accepts, so the question waits in the socket's backlog.
	err := Await(t.Context(), handle, 50*time.Millisecond)
	if !errors.Is(err, errSilent) || handle.exited(0) {
		t.Fatal(err)
	}

	go func() {
		for conn, err := listener.Accept(); err == nil; conn, err = listener.Accept() {
			_, _ = io.CopyN(io.Discard, conn, control.KeySize+1)

			call, _ := rpc.Read(conn)
			if call.Kind == "v1/Health" {
				_ = rpc.Send(conn, rpc.Frame{Offset: 0, Kind: doneFrame, Data: nil})
			}

			_ = conn.Close()
		}
	}()

	err = errors.Join(Await(t.Context(), handle, stopLimit), handle.Health(t.Context()))
	if err != nil || !errors.Is(Await(t.Context(), nil, stopLimit), workload.ErrUnsupported) {
		t.Fatal(err)
	}
}
