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
	"time"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/controlwire"
	"go.tbhb.dev/afakt/internal/platform/strictjson"
)

const (
	// CommandOp selects the JSON-RPC command protocol after the workload key.
	CommandOp           byte = 'R'
	requestTimeout           = 5 * time.Second
	defaultWriteTimeout      = 2 * time.Second
	unavailable              = "unavailable"
)

// The errors of a [Backend] and its [Tunnel] that say what happened between the
// supervisor and the guest. The one who implements them turns the errors of the
// guest's client into these.
var (
	// ErrCallNotSent is a call that never reached the guest, so it did nothing.
	ErrCallNotSent = errors.New("call not sent to the guest")
	// ErrSessionEnded is a call that the end of its session cut off.
	ErrSessionEnded = errors.New("guest session ended")
	// ErrGuestLost is a connection to the guest that closed for any other reason.
	ErrGuestLost = errors.New("guest connection lost")
	// ErrNotOpened is a stream of a command that the guest didn't open in time.
	// WriteFrame returns it.
	ErrNotOpened = errors.New("guest didn't open the command's stream in time")
	// ErrOutputLost is a stream that the guest closed cleanly without an exit
	// status. ReadFrame returns it.
	ErrOutputLost = errors.New("the guest gave up the command's output")
)

// GuestError is the guest's answer to a call that failed. Its Reason and Message
// are text from the guest, which Error quotes.
type GuestError guestv1.Error

func (e *GuestError) Error() string {
	return fmt.Sprintf("guest error %d %q: %q", e.Code, e.Data.Reason, e.Message)
}

// Tunnel carries raw command frames. Close detaches without ending the command.
type Tunnel interface {
	ReadFrame() (controlwire.Frame, error)
	WriteFrame(frame controlwire.Frame) error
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
	checker      *strictjson.Checker
	log          *slog.Logger
}

// NewRouter builds a Router validating requests against the guest schemas. log
// gets the internal errors.
func NewRouter(backend Backend, log *slog.Logger) (*Router, error) {
	checker, err := controlwire.NewChecker()
	if err != nil {
		return nil, fmt.Errorf("control schemas: %w", err)
	}

	return &Router{
		Backend: backend, WriteTimeout: defaultWriteTimeout, checker: checker, log: log,
	}, nil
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

	raw, err := controlwire.ReadMessage(conn)
	if err != nil || conn.SetReadDeadline(time.Time{}) != nil {
		return
	}

	req, err := strictjson.Decode[guestv1.Request](r.checker, "Request", raw)
	if err != nil {
		return
	}

	tunnel, result, err := r.dispatch(ctx, req)
	msg, merr := json.Marshal(r.makeReply(ctx, req, result, err))

	if merr != nil || conn.SetWriteDeadline(time.Now().Add(timeout)) != nil ||
		controlwire.WriteMessage(conn, msg) != nil || err != nil || tunnel == nil ||
		conn.SetWriteDeadline(time.Time{}) != nil {
		if tunnel != nil {
			_ = tunnel.Close()
		}

		return
	}

	bridge(ctx, conn, tunnel)
}

func (r *Router) makeReply(ctx context.Context, req guestv1.Request, result any, err error) any {
	if err == nil {
		body, merr := json.Marshal(result)
		if merr == nil {
			return guestv1.ResultResponse{Jsonrpc: guestv1.VersionN20, Id: req.Id, Result: body}
		}

		err = merr
	}

	reply := toError(err)
	if reply.Code == guestv1.ErrorCodeInternal {
		// Neither the code nor the reason says what failed.
		r.log.ErrorContext(ctx, "control call failed", "method", req.Method, "reason", err)
	}

	return guestv1.ErrorResponse{Jsonrpc: guestv1.VersionN20, Id: req.Id, Error: reply}
}

//nolint:ireturn // Tunnel is the caller's stream interface.
func (r *Router) dispatch(ctx context.Context, req guestv1.Request) (Tunnel, any, error) {
	switch req.Method {
	case "exec":
		return call(ctx, r, "ExecParams", req.Params, controlwire.CheckExec, r.Backend.Exec)
	case "attach":
		return call(ctx, r, "AttachParams", req.Params, controlwire.CheckAttach, r.Backend.Attach)
	case "signal":
		return call(
			ctx,
			r,
			"SignalParams",
			req.Params,
			controlwire.CheckSignal,
			unary(r.Backend.Signal),
		)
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
	params, err := strictjson.Decode[P](router.checker, def, data)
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

func toError(err error) guestv1.Error {
	if controlErr, ok := errors.AsType[*Error](err); ok {
		return guestv1.Error(*controlErr)
	}

	if guestErr, ok := errors.AsType[*GuestError](err); ok {
		return guestv1.Error(*guestErr)
	}

	code, reason, msg := guestv1.ErrorCodeInternal, "internal", "internal error"

	switch {
	case errors.Is(err, ErrCallNotSent):
		code, reason, msg = guestv1.ErrorCodeUnavailable, "not_sent", "call not sent to the guest"
	case errors.Is(err, ErrSessionEnded), errors.Is(err, ErrGuestLost):
		code, reason, msg = guestv1.ErrorCodeUnavailable, unavailable, "guest connection lost"
	case errors.Is(err, context.DeadlineExceeded):
		code, reason, msg = guestv1.ErrorCodeDeadlineExceeded, "deadline_exceeded", "timeout"
	case errors.Is(err, context.Canceled):
		code, reason, msg = guestv1.ErrorCodeUnavailable, unavailable, unavailable
	}

	return guestv1.Error{Code: code, Message: msg, Data: guestv1.ErrorData{Reason: reason}}
}

// bridge passes the frames on until the command has ended or its reader is
// gone. A reader that pauses makes the command wait.
func bridge(ctx context.Context, conn net.Conn, tunnel Tunnel) {
	defer context.AfterFunc(ctx, func() { _ = tunnel.Close(); _ = conn.Close() })()

	var done sync.WaitGroup

	done.Go(func() {
		defer func() { _ = tunnel.Close() }()

		for {
			frame, err := controlwire.ReadInput(conn)
			if err != nil {
				return
			}

			err = tunnel.WriteFrame(frame)
			if errors.Is(err, ErrNotOpened) {
				return // The command never gets its input, and could wait for it forever.
			}

			// A command that takes no more input still has output, so only the
			// end of its reader ends it.
			if err != nil {
				_, _ = io.Copy(io.Discard, conn)

				return
			}
		}
	})

	forwardOutput(conn, tunnel)

	_ = tunnel.Close()
	_ = conn.Close()

	done.Wait()
}

func forwardOutput(conn net.Conn, tunnel Tunnel) {
	for {
		frame, err := tunnel.ReadFrame()
		if err != nil {
			writeLost(conn, err)

			return
		}

		if controlwire.WriteFrame(conn, frame) != nil {
			return
		}
	}
}

func writeLost(conn net.Conn, err error) {
	if errors.Is(err, ErrOutputLost) {
		_ = controlwire.WriteFrame(conn, controlwire.Frame{
			Channel: controlwire.Status, Payload: []byte(`{"type":"exit","lost":true}`),
		})
	}
}
