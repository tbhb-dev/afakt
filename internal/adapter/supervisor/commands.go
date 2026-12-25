// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisor

import (
	"cmp"
	"context"
	"encoding/json/v2"
	"fmt"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/adapter/control"
	"go.tbhb.dev/afakt/internal/adapter/inbound/guestconn"
	shared "go.tbhb.dev/afakt/internal/support/guestconn"
	"go.tbhb.dev/afakt/internal/support/wire"
)

// maxCommands is the most commands that can be open at once. With the main
// process and the control stream, they take 131 of the session's 144 streams.
const maxCommands = 64

// Exec starts a command and returns its streams, with IDs of their own. The guest
// gets the call at most once. If ctx ends first, the command may still run, and
// then nobody gets its output. A command is open until its streams are free again,
// and one too many is refused at once.
//
//nolint:ireturn // the interface of control.Backend
func (g *Guest) Exec(
	ctx context.Context, params guestv1.ExecParams,
) (guestv1.ExecResult, control.Tunnel, error) {
	if params.Tunnel == nil {
		return guestv1.ExecResult{}, nil,
			refusal(guestv1.ErrorCodeInvalidParams, "invalid_params", "exec needs a tunnel")
	}

	select {
	case g.places <- struct{}{}:
	default:
		text := fmt.Sprintf("too many commands are open: at most %d can be at once", maxCommands)

		return guestv1.ExecResult{}, nil,
			refusal(guestv1.ErrorCodeResourceExhausted, "too_many_tasks", text)
	}

	exec := g.control.OpenExec(params.Id)

	go func() { <-exec.Freed(); <-g.places }() // The caller closes exec at the latest.

	params.Tunnel = &exec.Tunnel

	result, err := pass[guestv1.ExecResult](ctx, g, "exec", params)
	if err != nil {
		_ = exec.Close()

		return result, nil, err
	}

	return result, tunnel{exec}, nil
}

func refusal(code guestv1.ErrorCode, reason, message string) *control.Error {
	return &control.Error{Code: code, Message: message, Data: guestv1.ErrorData{Reason: reason}}
}

// Signal sends a signal to a command or to a container's main process. If that
// one still starts, the signal waits for it.
func (g *Guest) Signal(
	ctx context.Context, params guestv1.SignalParams,
) (guestv1.SignalResult, error) {
	if *cmp.Or(params.Container, params.TaskId, new("")) == mainTask {
		err := g.main.wait(ctx)
		if err != nil {
			return guestv1.SignalResult{}, err
		}
	}

	return pass[guestv1.SignalResult](ctx, g, "signal", params)
}

// Health asks the guest whether it's well.
func (g *Guest) Health(
	ctx context.Context, params guestv1.HealthParams,
) (guestv1.HealthResult, error) {
	return pass[guestv1.HealthResult](ctx, g, "health", params)
}

// pass sends one call to the guest, once. Its error stays as it is, because the
// router tells the client by it what went wrong.
//
//nolint:ireturn // the caller's own type
func pass[R any](ctx context.Context, guest *Guest, name string, params any) (R, error) {
	var result R

	err := guest.control.Call(ctx, name, params, &result)

	return result, err //nolint:wrapcheck // see above
}

// tunnel is a command's streams as the control socket has them.
type tunnel struct{ exec *guestconn.Exec }

// ReadFrame returns the next frame of the output. The last one has the exit code.
func (t tunnel) ReadFrame() (shared.Frame, error) {
	frame, err := t.exec.ReadFrame()
	if err == nil && frame.Channel == shared.Status {
		frame.Data, err = json.Marshal(frame.Status)
	}

	//nolint:wrapcheck // as it is
	return shared.Frame{Channel: frame.Channel, Payload: frame.Data}, err
}

// WriteFrame sends one frame of the input. It waits as long as the command
// doesn't read, until Close.
//
//nolint:wrapcheck // The errors stay as they are.
func (t tunnel) WriteFrame(frame shared.Frame) error {
	switch frame.Channel { //nolint:exhaustive // The router refuses the output's channels.
	case shared.Input:
		_, err := t.exec.Write(frame.Payload)

		return err
	case shared.EndOfInput:
		return t.exec.CloseWrite()
	default: // WindowSize
		size, err := wire.Decode[guestv1.TtySize](frame.Payload)
		if err != nil {
			return err
		}

		return t.exec.Resize(size)
	}
}

// Close gives up both streams. The command goes on.
func (t tunnel) Close() error { return t.exec.Close() } //nolint:wrapcheck // as it is
