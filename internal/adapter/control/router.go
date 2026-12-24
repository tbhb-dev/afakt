// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package control

import (
	"cmp"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"sync"
	"sync/atomic"
	"time"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/adapter/inbound/guestconn"
	shared "go.tbhb.dev/afakt/internal/support/guestconn"
	"go.tbhb.dev/afakt/internal/support/wire/guestrules"
	"go.tbhb.dev/afakt/internal/support/wirecheck"
)

const (
	// CommandOp selects the JSON-RPC command protocol after the workload key.
	CommandOp           byte = 'R'
	requestTimeout           = 5 * time.Second
	defaultWriteTimeout      = 2 * time.Second
)

// Tunnel carries raw command frames. Close detaches without ending the command.
type Tunnel interface {
	ReadFrame() (shared.Frame, error)
	WriteFrame(frame shared.Frame) error
	Close() error
}

// Backend runs the methods allowed on a workload's private control socket.
type Backend interface {
	Exec(ctx context.Context, params guestv1.ExecParams) (guestv1.ExecResult, Tunnel, error)
	Attach(ctx context.Context, params guestv1.AttachParams) (guestv1.AttachResult, Tunnel, error)
	Signal(ctx context.Context, params guestv1.SignalParams) (guestv1.SignalResult, error)
	Health(ctx context.Context, params guestv1.HealthParams) (guestv1.HealthResult, error)
}

// Error is a JSON-RPC error returned over the control socket. Its Message can be
// text from the guest, so show people what Error returns, which quotes it.
type Error guestv1.Error

func (e *Error) Error() string {
	return fmt.Sprintf("control error %d %s: %q", e.Code, e.Data.Reason, e.Message)
}

// Router serves one JSON-RPC request per authenticated control connection and,
// for exec (with a tunnel) or attach, bridges raw tunnel frames both ways.
type Router struct {
	Backend Backend
	// WriteTimeout is for the reply alone. Output waits for its reader.
	WriteTimeout time.Duration
	checker      *wirecheck.Checker
	log          *slog.Logger
}

// NewRouter builds a Router validating requests against the guest schemas. log
// gets the errors that the command only sees as internal ones.
func NewRouter(backend Backend, log *slog.Logger) (*Router, error) {
	checker, err := wirecheck.New(guestv1.Schemas)
	if err != nil {
		return nil, fmt.Errorf("control schemas: %w", err)
	}

	return &Router{Backend: backend, WriteTimeout: defaultWriteTimeout, checker: checker, log: log}, nil
}

// Serve handles one already-authenticated connection and closes it on return.
//
//nolint:cyclop // linear request guard sequence
func (r *Router) Serve(ctx context.Context, conn net.Conn) {
	defer func() { _ = conn.Close() }()
	defer context.AfterFunc(ctx, func() { _ = conn.Close() })()

	timeout := cmp.Or(r.WriteTimeout, defaultWriteTimeout)

	if conn.SetReadDeadline(time.Now().Add(requestTimeout)) != nil {
		return
	}

	raw, err := shared.ReadMessage(conn)
	if err != nil || conn.SetReadDeadline(time.Time{}) != nil {
		return
	}

	req, err := wirecheck.Decode[guestv1.Request](r.checker, "Request", raw)
	if err != nil {
		return
	}

	tunnel, result, err := r.dispatch(ctx, req)
	msg, merr := json.Marshal(r.makeReply(ctx, req, result, err))

	if merr != nil || conn.SetWriteDeadline(time.Now().Add(timeout)) != nil ||
		shared.WriteMessage(conn, msg) != nil || err != nil || tunnel == nil ||
		conn.SetWriteDeadline(time.Time{}) != nil {
		if tunnel != nil {
			_ = tunnel.Close()
		}

		return
	}

	r.bridge(ctx, conn, tunnel)
}

func (r *Router) makeReply(ctx context.Context, req guestv1.Request, result any, err error) any {
	if err == nil {
		body, merr := json.Marshal(result)
		if merr == nil {
			return guestv1.ResultResponse{Jsonrpc: guestv1.VersionN20, Id: req.Id, Result: body}
		}

		err = merr
	}

	reply, known := toError(err)
	if !known {
		r.log.ErrorContext(ctx, "command failed", "method", req.Method, "error", err)
	}

	return guestv1.ErrorResponse{Jsonrpc: guestv1.VersionN20, Id: req.Id, Error: reply}
}

//nolint:ireturn // Tunnel is the caller's stream interface.
func (r *Router) dispatch(ctx context.Context, req guestv1.Request) (Tunnel, any, error) {
	switch req.Method {
	case "exec":
		return call(ctx, r, "ExecParams", req.Params, guestrules.Exec, r.Backend.Exec)
	case "attach":
		return call(ctx, r, "AttachParams", req.Params, guestrules.Attach, r.Backend.Attach)
	case "signal":
		return call(ctx, r, "SignalParams", req.Params, guestrules.Signal, unary(r.Backend.Signal))
	case "health":
		return call(ctx, r, "HealthParams", req.Params, nil, unary(r.Backend.Health))
	default:
		return nil, nil, &Error{
			Code:    guestv1.ErrorCodeMethodNotFound,
			Message: fmt.Sprintf("method %q is not allowed", req.Method),
			Data:    guestv1.ErrorData{Reason: "method_not_allowed"},
		}
	}
}

//nolint:ireturn // Tunnel is the caller's stream interface.
func call[P, R any](
	ctx context.Context, router *Router, def string, data []byte,
	rule func(P) error, run func(context.Context, P) (R, Tunnel, error),
) (Tunnel, any, error) {
	params, err := wirecheck.Decode[P](router.checker, def, data)
	if err == nil && rule != nil {
		err = rule(params)
	}

	if err != nil {
		return nil, nil, &Error{
			Code: guestv1.ErrorCodeInvalidParams, Message: err.Error(),
			Data: guestv1.ErrorData{Reason: "invalid_params"},
		}
	}

	res, tun, err := run(ctx, params)

	return tun, res, err
}

func unary[P, R any](
	run func(context.Context, P) (R, error),
) func(context.Context, P) (R, Tunnel, error) {
	return func(ctx context.Context, params P) (R, Tunnel, error) {
		res, err := run(ctx, params)

		return res, nil, err
	}
}

// toError is what the command gets for err, and whether that says what failed.
func toError(err error) (guestv1.Error, bool) {
	if controlErr, ok := errors.AsType[*Error](err); ok {
		return guestv1.Error(*controlErr), true
	}

	if guestErr, ok := errors.AsType[*guestconn.GuestError](err); ok {
		return guestv1.Error(*guestErr), true
	}

	code, reason, msg := guestv1.ErrorCodeInternal, "internal", "internal error"

	switch {
	case errors.Is(err, guestconn.ErrSessionEnded), errors.Is(err, guestconn.ErrLost):
		code, reason, msg = guestv1.ErrorCodeUnavailable, "unavailable", "guest connection lost"
	case errors.Is(err, context.DeadlineExceeded):
		code, reason, msg = guestv1.ErrorCodeDeadlineExceeded, "deadline_exceeded", "timeout"
	case errors.Is(err, context.Canceled):
		code, reason, msg = guestv1.ErrorCodeUnavailable, "unavailable", "unavailable"
	}

	return guestv1.Error{Code: code, Message: msg, Data: guestv1.ErrorData{Reason: reason}},
		code != guestv1.ErrorCodeInternal
}

// bridge passes the frames on until the command has ended or its reader is
// gone. A reader that pauses makes the command wait.
func (r *Router) bridge(ctx context.Context, conn net.Conn, tunnel Tunnel) {
	defer context.AfterFunc(ctx, func() { _ = tunnel.Close(); _ = conn.Close() })()

	var (
		done   sync.WaitGroup
		left   atomic.Bool // the reader is gone
		exited bool
	)

	done.Go(func() {
		defer func() { left.Store(true); _ = tunnel.Close() }()

		r.passInput(ctx, conn, tunnel)
	})

	for {
		frame, err := tunnel.ReadFrame()
		if err != nil {
			// Without a status, this would look like the command's own end.
			if !exited && !left.Load() && ctx.Err() == nil {
				r.log.ErrorContext(ctx, "command output lost", "error", err)

				_ = shared.WriteFrame(conn, shared.Frame{
					Channel: shared.Status, Payload: []byte(`{"type":"exit","lost":true}`),
				})
			}

			break
		}

		if shared.WriteFrame(conn, frame) != nil {
			break
		}

		exited = exited || isExit(frame)
	}

	_ = tunnel.Close()
	_ = conn.Close()

	done.Wait()
}

// passInput returns once the reader is gone. A command that takes no more input
// still has output, so an error of the tunnel doesn't end it.
func (r *Router) passInput(ctx context.Context, conn net.Conn, tunnel Tunnel) {
	for {
		frame, err := shared.ReadInput(conn)
		if err != nil {
			return
		}

		err = tunnel.WriteFrame(frame)
		if err != nil {
			if !errors.Is(err, guestconn.ErrExited) {
				r.log.ErrorContext(ctx, "command input lost", "error", err)
			}

			_, _ = io.Copy(io.Discard, conn)

			return
		}
	}
}

func isExit(frame shared.Frame) bool {
	var status guestv1.ExecStatus

	return frame.Channel == shared.Status && json.Unmarshal(frame.Payload, &status) == nil &&
		status.Type == guestv1.ExecStatusTypeExit
}
