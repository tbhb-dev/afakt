// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package hostconn

import (
	"cmp"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/support/wire"
	"go.tbhb.dev/afakt/internal/support/wire/guestrules"
)

const (
	// shutdownLinger is how long the session stays after the answer to
	// shutdown, so that the answer leaves before the guest powers off.
	shutdownLinger = time.Second
	maxErrorText   = 2048

	// The time limits of the methods: a default, and the most.
	quick, quickest = time.Second, 5 * time.Second
	start, slowest  = 10 * time.Second, time.Minute
	long, longest   = 10 * time.Minute, time.Hour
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
)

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
		"health":           bind(quick, quickest, c.Health, nil),
		"syncClock":        bind(quick, quickest, c.SyncClock, nil),
		"container.create": bind(long, longest, c.ContainerCreate, guestrules.ContainerCreate),
		"container.start":  bind(start, slowest, c.ContainerStart, guestrules.ContainerStart),
		"exec":             bind(start, slowest, c.Exec, guestrules.Exec),
		"attach":           bind(quick, quickest, c.Attach, guestrules.Attach),
		"signal":           bind(quick, quickest, c.Signal, guestrules.Signal),
		// The grace period comes on top of the default.
		"shutdown": bind(start, shutdownLimit, c.Shutdown, nil),
	}
}

type server struct {
	session *Session
	table   map[guestv1.Method]method

	running  sync.WaitGroup
	closing  bool        // a shutdown arrived; only the reader uses it
	answered atomic.Bool // and was answered
}

// Serve answers the host's calls, which run beside each other. It returns nil
// once a shutdown was answered and the session has ended, so that the caller
// can power off. It returns an error when the session is lost before that. It
// takes the place of Receive, and ends the session when ctx ends.
func (s *Session) Serve(ctx context.Context, calls Calls) error {
	ctx, cancel := context.WithCancel(ctx)
	server := &server{session: s, table: calls.table()} //nolint:exhaustruct_v5 // zero is right
	stop := context.AfterFunc(ctx, s.end)

	err := server.read(ctx)

	stop()
	cancel()
	server.running.Wait() // a shutdown goes on to its end

	if server.answered.Load() {
		return nil
	}

	s.end()

	return fmt.Errorf("guest connection lost: %w", err)
}

func (s *server) read(ctx context.Context) error {
	for {
		message, err := s.session.Receive()
		if err != nil {
			return err
		}

		// A notification has no id, and none is acted on.
		request, err := wire.Decode[guestv1.Request](message)
		if err != nil {
			return err
		}

		if request.Id != "" {
			s.call(ctx, request)
		}
	}
}

// call starts one call, or refuses it.
func (s *server) call(ctx context.Context, request guestv1.Request) {
	work, timeout, err := s.prepare(request)
	if err != nil {
		// Beside the reader, which a slow write mustn't hold up.
		s.running.Go(func() { s.answer(request.Id, nil, err) })

		return
	}

	shutdown := request.Method == "shutdown"
	if shutdown {
		s.closing = true
		ctx = context.WithoutCancel(ctx) // a lost session doesn't stop the save
	}

	s.running.Go(func() {
		ctx, cancel := context.WithTimeout(ctx, timeout)
		defer cancel()

		result, err := await(ctx, work)
		s.answer(request.Id, result, err)

		if shutdown {
			s.answered.Store(true)
			time.AfterFunc(shutdownLinger, s.session.end)
		}
	})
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

// await runs work, and stops waiting for it when its time is up.
func await(ctx context.Context, work run) (any, error) {
	type outcome struct {
		result any
		err    error
	}

	done := make(chan outcome, 1)

	go func() {
		result, err := work(ctx)
		done <- outcome{result, err}
	}()

	select {
	case got := <-done:
		if got.err == nil || ctx.Err() == nil {
			return got.result, got.err
		}
	case <-ctx.Done():
	}

	return nil, failure(guestv1.ErrorCodeDeadlineExceeded, "deadline_exceeded", errTimeout)
}

// answer sends the response to one request. A response that can't be sent is
// dropped: the session is lost then, or ends now.
func (s *server) answer(request guestv1.RequestId, result any, failed error) {
	var response any

	body, err := json.Marshal(result)

	failed = cmp.Or(failed, err)
	if failed == nil {
		response = guestv1.ResultResponse{Id: request, Jsonrpc: guestv1.VersionN20, Result: body}
	} else {
		known := failure(guestv1.ErrorCodeInternal, "internal", failed)
		errors.As(failed, &known) // leaves it as it is without one

		text := failed.Error()
		text = strings.ToValidUTF8(text[:min(len(text), maxErrorText)], "")
		data := guestv1.ErrorData{Reason: known.Reason}
		response = guestv1.ErrorResponse{
			Id: request, Jsonrpc: guestv1.VersionN20,
			Error: guestv1.Error{Code: known.Code, Data: data, Message: text},
		}
	}

	message, err := json.Marshal(response)
	if err != nil || s.session.Send(message) != nil {
		s.session.end()
	}
}
