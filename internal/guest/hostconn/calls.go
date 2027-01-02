// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package hostconn

import (
	"cmp"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/support/safego"
	"go.tbhb.dev/afakt/internal/support/wire"
)

// The methods that admission counts on their own, and the three to cancel.
const (
	methodHealth, methodShutdown guestv1.Method = "health", "shutdown"

	methodExec, methodCheckout, methodDiff guestv1.Method = "exec", "workspace.checkout",
		"workspaceDiff"
)

const (
	// shutdownLinger is how long the session stays after the answer to
	// shutdown, so that the answer leaves before the guest powers off.
	shutdownLinger = time.Second
	// maxCalls is the most calls that run at once: the most that the host's
	// max_calls can be. Calls of health are counted on their own, with the same
	// limit.
	maxCalls = 16
	// maxGraceMs is the longest grace_ms of the schema of shutdown.
	maxGraceMs = 60_000
	// maxText is the most bytes of an error's text that the host gets. The
	// schema allows as many characters.
	maxText = 2048
)

// CallError is an error of a function, with what the host is to act on. Any
// other error reaches the host as an internal one.
type CallError struct {
	Code   guestv1.ErrorCode
	Reason string
	Err    error
}

func (e *CallError) Error() string { return e.Err.Error() }

func failure(code guestv1.ErrorCode, reason string, err error) *CallError {
	return &CallError{Code: code, Reason: reason, Err: err}
}

var (
	errTimeout  = errors.New("the call ran out of time")
	errShutdown = errors.New("the guest is shutting down")
	errMethod   = errors.New("unknown method")
	errLost     = errors.New("the session was lost")
	errGrace    = errors.New("grace_ms is out of range")
	errBusy     = errors.New("too many calls are running")
	errRunning  = errors.New("a call with this id is running")
	errPanic    = errors.New("the call panicked")
	errSize     = errors.New("the answer is too large")
	errCanceled = errors.New("the host canceled the call")
)

type requestKey struct{}

// RequestID returns the id of the request whose function has ctx, for what the
// guest reports about that request later. It's empty without one.
func RequestID(ctx context.Context) guestv1.RequestId {
	id, _ := ctx.Value(requestKey{}).(guestv1.RequestId)

	return id
}

// call is a call that runs now.
type call struct {
	method guestv1.Method
	cancel context.CancelCauseFunc // nil if the host can't cancel it
}

type server struct {
	session  *Session
	table    map[guestv1.Method]method
	canceled func(guestv1.RequestId) // can be nil

	running sync.WaitGroup
	closing bool  // a shutdown arrived; the reader sets it
	unsaved error // why it failed; read once running is done

	mu   sync.Mutex
	open map[guestv1.RequestId]call
}

// Serve answers the host's calls, which run beside each other. It returns nil
// only if a shutdown worked and its answer was sent, so that the caller can
// power off. It returns an error when the shutdown failed, or when the session
// is lost before one. It takes the place of Receive, and ends the session when ctx ends.
func (s *Session) Serve(ctx context.Context, calls Calls) error {
	ctx, cancel := context.WithCancel(ctx)
	//nolint:exhaustruct_v5 // zero is right
	server := &server{
		session: s, table: calls.table(), canceled: calls.Canceled,
		open: map[guestv1.RequestId]call{},
	}
	stop := context.AfterFunc(ctx, s.end)

	err := server.read(ctx)

	stop()
	cancel()
	server.running.Wait() // a shutdown goes on to its end

	if server.closing && server.unsaved == nil {
		return nil
	}

	s.end()

	if server.closing {
		return fmt.Errorf("shutdown: %w", server.unsaved)
	}

	return fmt.Errorf("guest connection lost: %w", err)
}

func (s *server) read(ctx context.Context) error {
	for {
		message, err := s.session.Receive()
		if err != nil {
			return err
		}

		request, err := wire.Decode[guestv1.Request](message)
		if err != nil {
			return err
		}

		// A notification has no id. Any other than a cancel is ignored.
		switch {
		case request.Id != "":
			s.call(ctx, request)
		case request.Method == "$/cancelRequest":
			s.cancel(request.Params)
		}
	}
}

// cancel ends an exec, a checkout or a diff, and nothing else: a call that's cut
// off halfway, such as a save, would help nobody. Without an open call, the exec
// can have its answer.
func (s *server) cancel(params []byte) {
	notice, err := wire.Decode[guestv1.CancelRequestParams](params)
	if err != nil || notice.Id == "" {
		return
	}

	s.mu.Lock()
	open, found := s.open[notice.Id]
	s.mu.Unlock()

	if found && open.cancel == nil {
		return
	}

	// This comes first, so that an exec which Canceled doesn't find yet sees it.
	if found {
		open.cancel(errCanceled)
	}

	if s.canceled != nil {
		s.canceled(notice.Id)
	}
}

// call starts one call, or refuses it.
func (s *server) call(ctx context.Context, request guestv1.Request) {
	shutdown, session := request.Method == methodShutdown, ctx
	ctx, cancel := context.WithCancelCause(ctx)
	admitted := call{request.Method, nil}

	switch request.Method {
	case methodExec, methodCheckout, methodDiff:
		admitted.cancel = cancel
	}

	work, timeout, settles, err := s.prepare(request)
	if err == nil {
		err = s.admit(request.Id, admitted)
	}

	if err != nil {
		cancel(nil)
		// Beside the reader, which a slow write mustn't hold up.
		s.running.Go(func() { _ = s.answer(request.Id, nil, err) })

		return
	}

	if shutdown {
		s.closing = true
		ctx = context.WithoutCancel(ctx) // a lost session doesn't stop the save
	}

	s.running.Go(func() {
		defer cancel(nil)

		ctx, stop := limit(ctx, timeout)
		defer stop()

		result, err := await(
			context.WithValue(ctx, requestKey{}, request.Id),
			session,
			work,
			settles,
		)

		// Before the answer, after which the host may send its next call.
		s.mu.Lock()
		delete(s.open, request.Id)
		s.mu.Unlock()

		err = s.answer(request.Id, result, err)

		if shutdown {
			s.unsaved = err
			time.AfterFunc(shutdownLinger, s.session.end)
		}
	})
}

// limit is ctx with a call's time limit, if it has one.
func limit(ctx context.Context, timeout time.Duration) (context.Context, context.CancelFunc) {
	if timeout == 0 {
		return context.WithCancel(ctx)
	}

	return context.WithTimeout(ctx, timeout)
}

// admit counts a call as running, or refuses it.
func (s *server) admit(callID guestv1.RequestId, admitted call) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.open[callID].method != "" {
		return failure(guestv1.ErrorCodeInvalidRequest, "duplicate_id", errRunning)
	}

	// Health has a count of its own, so that commands don't hold it up.
	name, running := admitted.method, 0

	for _, open := range s.open {
		other := open.method
		if other != methodShutdown && (other == methodHealth) == (name == methodHealth) {
			running++
		}
	}

	// A save is never refused as one call too many.
	if name != methodShutdown && running >= maxCalls {
		return failure(guestv1.ErrorCodeResourceExhausted, "too_many_calls", errBusy)
	}

	s.open[callID] = admitted

	return nil
}

// prepare finds the method of a request and reads its params. It returns what
// to run, its time limit, and whether its answer waits for it.
func (s *server) prepare(request guestv1.Request) (run, time.Duration, bool, error) {
	if s.closing {
		return nil, 0, false, failure(guestv1.ErrorCodeUnavailable, "shutting_down", errShutdown)
	}

	method, ok := s.table[request.Method]
	if !ok || method.prepare == nil {
		return nil, 0, false, failure(guestv1.ErrorCodeMethodNotFound, "unknown_method", errMethod)
	}

	var common struct {
		Meta  guestv1.Meta `json:"_meta"`    //nolint:tagliatelle // the schema's name
		Grace int          `json:"grace_ms"` //nolint:tagliatelle // only shutdown has it
	}

	// The typed decode checks the whole object, before these are read from it.
	work, err := method.prepare(request.Params)
	if err == nil {
		err = json.Unmarshal(request.Params, &common)
	}

	if err != nil {
		return nil, 0, false, failure(guestv1.ErrorCodeInvalidParams, "invalid_params", err)
	}

	var asked int
	if common.Meta.TimeoutMs != nil {
		asked = *common.Meta.TimeoutMs
	}

	if asked > int(method.limit/time.Millisecond) {
		return nil, 0, false, failure(
			guestv1.ErrorCodeInvalidParams,
			"timeout_too_long",
			errTimeout,
		)
	}

	grace := time.Duration(common.Grace) * time.Millisecond

	limited := cmp.Or(time.Duration(max(asked, 0))*time.Millisecond, method.timeout+grace)

	return work, limited, method.settles, nil
}

// await runs work, and stops waiting for it when its time is up. It waits for
// canceled work as long as session lasts, because its command may still start.
// Work that settles it waits for in each case, and takes a CallError of it as the
// answer.
func await(ctx, session context.Context, work run, settles bool) (any, error) {
	type outcome struct {
		result any
		err    error
	}

	done := make(chan outcome, 1)

	go func() {
		var got outcome

		// A panic here would end the guest, and leave the call open.
		defer func() {
			if value := recover(); value != nil {
				// The value can hold a secret, so neither the log nor the host gets it.
				slog.ErrorContext(ctx, "call panicked",
					"type", fmt.Sprintf("%T", value), "place", safego.Place())

				got = outcome{nil, errPanic}
			}

			done <- got
		}()

		got.result, got.err = work(ctx)
	}()

	got := outcome{nil, errLost}

	select {
	case got = <-done:
	case <-ctx.Done():
		if settles || errors.Is(context.Cause(ctx), errCanceled) {
			select {
			case got = <-done:
			case <-session.Done():
			}
		}
	}

	if stands(ctx, got.err, settles) {
		return got.result, got.err
	}

	return nil, cutOff(ctx)
}

// stands reports whether what a function returned, with err, is the answer of
// its call, whose context may have ended.
func stands(ctx context.Context, err error, settles bool) bool {
	_, decided := errors.AsType[*CallError](err)

	return err == nil || ctx.Err() == nil || settles && decided
}
