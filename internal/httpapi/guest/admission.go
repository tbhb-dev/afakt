// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package guest

import (
	"context"
	"errors"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
)

// maxCalls is the most calls that run at once. Calls of health are counted on their own, with the same limit.
const maxCalls = 16

// The time that a call gets. A call without one waits, so that it waits for a paused guest.
const (
	quickLimit    = time.Second
	checkoutLimit = 5 * time.Minute
	diffLimit     = 10 * time.Minute
	saveLimit     = 10 * time.Second // shutdown's grace period comes on top
)

var (
	errTimeout  = errors.New("the call ran out of time")
	errCanceled = errors.New("the host canceled the call")
	errShutdown = errors.New("the guest is shutting down")
	errLost     = errors.New("the session was lost")
	errBusy     = errors.New("too many calls are running")
	errRunning  = errors.New("a call with this id is running")
	errPanic    = errors.New("the call panicked")
)

// call is one call that answers with a status and at most one JSON object.
type call struct {
	id      string        // the host can cancel it, if not empty
	timeout time.Duration // 0 is none
	// settles says that the answer waits for the work to return, also once its context has ended.
	settles  bool
	health   bool
	shutdown bool
}

// ordinary is a call that waits for as long as it takes, unless timeout says otherwise.
func ordinary(timeout time.Duration) call {
	return call{id: "", timeout: timeout, settles: false, health: false, shutdown: false}
}

type work func(context.Context) (any, error)

// run admits a call, does its work within its time, and returns what the work answered.
func (h *Handler) run(session context.Context, spec call, task work) (any, error) {
	ctx, cancel := context.WithCancelCause(session)
	defer cancel(nil)

	err := h.admit(spec, cancel)
	if err != nil {
		return nil, err
	}

	// Before the answer, after which the host may send its next call.
	defer h.release(spec)

	if spec.shutdown {
		ctx = context.WithoutCancel(ctx) // a lost session doesn't stop the save
	}

	if spec.timeout > 0 {
		var stop context.CancelFunc

		ctx, stop = context.WithTimeout(ctx, spec.timeout)
		defer stop()
	}

	return await(ctx, session, spec.settles, task)
}

func (h *Handler) admit(spec call, cancel context.CancelCauseFunc) error {
	h.mu.Lock()
	defer h.mu.Unlock()

	switch {
	case h.closing:
		return failure(workloads.GuestUnavailable, "shutting_down", errShutdown)
	case spec.shutdown: // A save is never refused as one call too many.
		h.closing = true
		h.stopping.Add(1)

		return nil
	case spec.id != "" && h.open[spec.id] != nil:
		return failure(workloads.GuestInvalid, "duplicate_id", errRunning)
	}

	count := h.count(spec)
	if *count >= maxCalls {
		return failure(workloads.GuestResourceExhausted, "too_many_calls", errBusy)
	}

	*count++

	if spec.id != "" {
		h.open[spec.id] = cancel
	}

	return nil
}

// count is where a call is counted. Health has a count of its own, so that commands don't hold it up.
func (h *Handler) count(spec call) *int {
	if spec.health {
		return &h.health
	}

	return &h.calls
}

func (h *Handler) release(spec call) {
	h.mu.Lock()
	defer h.mu.Unlock()

	if spec.shutdown {
		return
	}

	*h.count(spec)--

	if spec.id != "" {
		delete(h.open, spec.id)
	}
}

// cancel ends the call with this id, if it runs.
func (h *Handler) cancel(callID string) {
	h.mu.Lock()
	stop := h.open[callID]
	h.mu.Unlock()

	// This comes first, so that an exec which the guest doesn't find yet sees it.
	if stop != nil {
		stop(errCanceled)
	}

	h.guest.Cancel(callID)
}

type outcome struct {
	result any
	err    error
}

// start runs task on a goroutine of its own, and reports what it returned.
func start(ctx context.Context, task work) <-chan outcome {
	done := make(chan outcome, 1)

	go func() {
		var got outcome

		// A panic here would end the guest, and leave the call open.
		defer func() {
			if value := recover(); value != nil {
				logPanic(ctx, value)

				got = outcome{nil, errPanic}
			}

			done <- got
		}()

		got.result, got.err = task(ctx)
	}()

	return done
}

// await runs task, and stops waiting for it when its time is up. It waits for canceled work as long as session
// lasts, because its command may still start. Work that settles it waits for in each case, and takes a GuestError
// of it as the answer.
func await(ctx, session context.Context, settles bool, task work) (any, error) {
	done := start(ctx, task)

	var got outcome

	select {
	case got = <-done:
	case <-ctx.Done():
		got = outcome{nil, errLost}
		if settles || errors.Is(context.Cause(ctx), errCanceled) {
			got = settle(session, done)
		}
	}

	_, decided := errors.AsType[*workloads.GuestError](got.err)
	if got.err == nil || ctx.Err() == nil || settles && decided {
		return got.result, got.err
	}

	return nil, cutOff(ctx)
}

// settle waits for work whose time is up, as long as the session lasts.
func settle(session context.Context, done <-chan outcome) outcome {
	select {
	case got := <-done:
		return got
	case <-session.Done():
		return outcome{nil, errLost}
	}
}

// cutOff is the error of a call whose context has ended.
func cutOff(ctx context.Context) error {
	switch why := context.Cause(ctx); {
	case errors.Is(why, errCanceled):
		return failure(workloads.GuestCanceled, "canceled", errCanceled)
	case errors.Is(why, context.DeadlineExceeded):
		return failure(workloads.GuestDeadlineExceeded, "deadline_exceeded", errTimeout)
	default:
		return failure(workloads.GuestUnavailable, "session_lost", errLost)
	}
}
