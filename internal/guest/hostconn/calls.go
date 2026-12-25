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
	"strings"
	"sync"
	"time"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	shared "go.tbhb.dev/afakt/internal/support/guestconn"
	"go.tbhb.dev/afakt/internal/support/safego"
	"go.tbhb.dev/afakt/internal/support/wire"
	"go.tbhb.dev/afakt/internal/support/wire/guestrules"
)

// The methods that admission counts on their own, and the only one to cancel.
const methodHealth, methodShutdown, methodExec guestv1.Method = "health", "shutdown", "exec"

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

	// The time limits of the methods: a default, and the most. The default of 0
	// is none, so that the call waits for a paused guest.
	unlimited       = time.Duration(0)
	quick, quickest = time.Second, 5 * time.Second
	slowest         = time.Minute
	longest         = time.Hour
	save            = 10 * time.Second
	shutdownLimit   = 70 * time.Second
)

// Calls are the functions behind the host's methods. A method with a nil
// function is unknown. A function returns once its context ends.
type Calls struct {
	Health          func(context.Context, guestv1.HealthParams) (guestv1.HealthResult, error)
	SyncClock       func(context.Context, guestv1.SyncClockParams) (guestv1.SyncClockResult, error)
	ContainerCreate func(context.Context, guestv1.ContainerCreateParams) (guestv1.ContainerCreateResult, error)
	ContainerStart  func(context.Context, guestv1.ContainerStartParams) (guestv1.ContainerStartResult, error)
	Exec            func(context.Context, guestv1.ExecParams) (guestv1.ExecResult, error)
	Attach          func(context.Context, guestv1.AttachParams) (guestv1.AttachResult, error)
	Signal          func(context.Context, guestv1.SignalParams) (guestv1.SignalResult, error)
	Shutdown        func(context.Context, guestv1.ShutdownParams) (guestv1.ShutdownResult, error)
	// Canceled hears of each exec that the host has canceled, also after its
	// answer. It returns at once.
	Canceled func(guestv1.RequestId)
}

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

type run func(context.Context) (any, error)

type method struct {
	timeout, limit time.Duration // the default, and the most a host may ask for
	prepare        func(params []byte) (run, error)
}

func bind[P, R any](
	timeout, limit time.Duration,
	function func(context.Context, P) (R, error),
	check func(P) error,
) method {
	if function == nil {
		return method{} //nolint:exhaustruct_v5 // unknown
	}

	return method{timeout, limit, func(data []byte) (run, error) {
		params, err := wire.Decode[P](data)
		if err == nil && check != nil {
			err = check(params)
		}

		return func(ctx context.Context) (any, error) { return function(ctx, params) }, err
	}}
}

func (c Calls) table() map[guestv1.Method]method {
	return map[guestv1.Method]method{
		methodHealth:       bind(quick, quickest, c.Health, nil),
		"syncClock":        bind(quick, quickest, c.SyncClock, nil),
		"container.create": bind(unlimited, longest, c.ContainerCreate, guestrules.ContainerCreate),
		"container.start":  bind(unlimited, slowest, c.ContainerStart, guestrules.ContainerStart),
		methodExec:         bind(unlimited, slowest, c.Exec, guestrules.Exec),
		"attach":           bind(unlimited, quickest, c.Attach, guestrules.Attach),
		"signal":           bind(unlimited, quickest, c.Signal, guestrules.Signal),
		// The grace period comes on top of the default.
		methodShutdown: bind(save, shutdownLimit, c.Shutdown, checkGrace),
	}
}

// checkGrace checks what the typed decode of shutdown doesn't.
func checkGrace(params guestv1.ShutdownParams) error {
	if grace := params.GraceMs; grace != nil && (*grace < 0 || *grace > maxGraceMs) {
		return errGrace
	}

	return nil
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

// cancel ends an exec, and nothing else: a call that's cut off halfway, such as a
// save, would help nobody. Without an open call, the exec can have its answer.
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

	if request.Method == methodExec {
		admitted.cancel = cancel
	}

	work, timeout, err := s.prepare(request)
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

		result, err := await(context.WithValue(ctx, requestKey{}, request.Id), session, work)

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

// prepare finds the method of a request and reads its params.
func (s *server) prepare(request guestv1.Request) (run, time.Duration, error) {
	if s.closing {
		return nil, 0, failure(guestv1.ErrorCodeUnavailable, "shutting_down", errShutdown)
	}

	method, ok := s.table[request.Method]
	if !ok || method.prepare == nil {
		return nil, 0, failure(guestv1.ErrorCodeMethodNotFound, "unknown_method", errMethod)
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
		return nil, 0, failure(guestv1.ErrorCodeInvalidParams, "invalid_params", err)
	}

	var asked int
	if common.Meta.TimeoutMs != nil {
		asked = *common.Meta.TimeoutMs
	}

	if asked > int(method.limit/time.Millisecond) {
		return nil, 0, failure(guestv1.ErrorCodeInvalidParams, "timeout_too_long", errTimeout)
	}

	grace := time.Duration(common.Grace) * time.Millisecond

	return work, cmp.Or(time.Duration(max(asked, 0))*time.Millisecond, method.timeout+grace), nil
}

// await runs work, and stops waiting for it when its time is up. It waits for
// canceled work as long as session lasts, because its command may still start.
func await(ctx, session context.Context, work run) (any, error) {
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
		if errors.Is(context.Cause(ctx), errCanceled) {
			select {
			case got = <-done:
			case <-session.Done():
			}
		}
	}

	if got.err == nil || ctx.Err() == nil {
		return got.result, got.err
	}

	return nil, cutOff(ctx)
}

// cutOff is the error of a call whose context has ended.
func cutOff(ctx context.Context) error {
	switch why := context.Cause(ctx); {
	case errors.Is(why, errCanceled):
		return failure(guestv1.ErrorCodeCancelled, "canceled", errCanceled)
	case errors.Is(why, context.DeadlineExceeded):
		return failure(guestv1.ErrorCodeDeadlineExceeded, "deadline_exceeded", errTimeout)
	default:
		return failure(guestv1.ErrorCodeUnavailable, "session_lost", errLost)
	}
}

// answer sends the response to one request, and returns why the call failed or
// its response wasn't sent. A response that can't be sent is dropped: the
// session is lost then, or ends now.
func (s *server) answer(request guestv1.RequestId, result any, failed error) error {
	message, failed := encode(request, result, failed)

	err := s.session.Send(message)
	if err != nil {
		s.session.end()
	}

	return errors.Join(failed, err)
}

// encode builds the response to one request, and returns the error that it
// reports. The host gets the error's text too, as valid UTF-8 and cut to maxText.
func encode(request guestv1.RequestId, result any, failed error) ([]byte, error) {
	if failed == nil {
		var message []byte

		body, err := json.Marshal(result)
		if err == nil {
			message, err = json.Marshal(guestv1.ResultResponse{
				Id: request, Jsonrpc: guestv1.VersionN20, Result: body,
			})
		}

		if err == nil && len(message) <= shared.MaxMessage {
			return message, nil
		}

		failed = failure(guestv1.ErrorCodeInternal, "result_too_large", cmp.Or(err, errSize))
	}

	known := failure(guestv1.ErrorCodeInternal, "internal", failed)
	errors.As(failed, &known) // leaves it as it is without one

	text := strings.ToValidUTF8(failed.Error(), "\uFFFD")
	text = strings.ToValidUTF8(text[:min(len(text), maxText)], "") // drops half a character
	message, err := json.Marshal(guestv1.ErrorResponse{
		Id: request, Jsonrpc: guestv1.VersionN20,
		Error: guestv1.Error{
			Code: known.Code, Data: guestv1.ErrorData{Reason: known.Reason}, Message: text,
		},
	})

	return message, cmp.Or(err, failed) //nolint:wrapcheck // no message ends the session
}
