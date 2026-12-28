// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build darwin || linux

package vmprovider

import (
	"context"
	"errors"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/adapter/control"
	"go.tbhb.dev/afakt/internal/domain/workload"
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

	const limit = time.Minute

	unheard := errors.Join(workload.ErrStopped, errUnheard)
	late := &control.Error{
		Code: guestv1.ErrorCodeDeadlineExceeded, Message: "timeout",
		Data: guestv1.ErrorData{Reason: "deadline_exceeded"},
	}
	unsent := &control.Error{
		Code: guestv1.ErrorCodeUnavailable, Message: "call not sent to the guest",
		Data: guestv1.ErrorData{Reason: "not_sent"},
	}

	for name, test := range map[string]awaitCase{
		"no answer":   {[]reply{{2 * limit, nil}}, false, 0, errUnanswered, limit + askAgain},
		"just inside": {[]reply{{limit - 1, nil}}, false, 0, nil, limit - 1},
		"error":       {[]reply{{0, new(control.Error)}}, false, 0, nil, askAgain},
		"supervisor answers for a silent guest": {
			[]reply{{2 * time.Second, late}}, false, 0, errUnanswered, limit + askAgain,
		},
		"request not sent":  {[]reply{{0, unsent}}, false, 0, errUnanswered, limit + askAgain},
		"guest comes back":  {[]reply{{2 * time.Second, late}, {0, nil}}, false, 0, nil, 2*time.Second + askAgain},
		"no reply":          {[]reply{{0, control.ErrNoReply}}, false, 0, control.ErrNoReply, askAgain + answerLimit},
		"no socket":         {[]reply{{0, unheard}}, false, 0, errUnanswered, limit + askAgain},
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

// ask gives the replies one after the other, and counts the questions.
func (test awaitCase) ask(asked *int) func(context.Context) error {
	return func(wait context.Context) error {
		next := test.replies[min(*asked, len(test.replies)-1)]
		*asked++

		select {
		case <-time.After(next.after):
			return next.err
		case <-wait.Done():
			return wait.Err() // The end of the wait closes the connection.
		}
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

	asked, start := 0, time.Now()
	err := handle.answers(ctx, limit, test.ask(&asked))
	took := time.Since(start)

	if !errors.Is(err, test.want) || took > test.took || took < test.took-askAgain {
		t.Fatalf("%v after %v, want %v after %v", err, took, test.want, test.took)
	}

	if asked < len(test.replies) {
		t.Fatalf("asked %d times, want %d", asked, len(test.replies))
	}

	if errors.Is(test.want, control.ErrNoReply) {
		checkVersionAdvice(t, err)
	}
}

func checkVersionAdvice(t *testing.T, err error) {
	t.Helper()

	if err == nil || !strings.Contains(err.Error(), "another version of afakt") ||
		!strings.Contains(err.Error(), "afakt workload delete --local") {
		t.Fatalf("missing version or delete advice: %v", err)
	}
}

func TestAwaitNoReplyThenExits(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		handle := new(guest)
		handle.done = make(chan struct{})

		time.AfterFunc(askAgain+time.Millisecond, func() { close(handle.done) })

		err := handle.answers(t.Context(), time.Minute, func(context.Context) error {
			return control.ErrNoReply
		})
		if err == nil || !errors.Is(err, workload.ErrStopped) ||
			strings.Contains(err.Error(), "version") || strings.Contains(err.Error(), "delete") {
			t.Fatalf("want stopped without version/delete advice, got %v", err)
		}
	})
}

// Await gives up on a guest that takes the question and says nothing, leaves its
// workload running, and sees the answer once there's one.
func TestAwaitAsks(t *testing.T) {
	t.Parallel()

	handle, listener, _ := followed(t)

	// Nobody accepts, so the question waits in the socket's backlog.
	err := Await(t.Context(), handle, 50*time.Millisecond)
	if !errors.Is(err, errUnanswered) || handle.exited(0) {
		t.Fatal(err)
	}

	route(t, handle, listener)

	err = errors.Join(Await(t.Context(), handle, stopLimit), handle.Health(t.Context()))
	if err != nil || !errors.Is(Await(t.Context(), nil, stopLimit), workload.ErrUnsupported) {
		t.Fatal(err)
	}
}
