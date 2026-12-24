// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisor

import (
	"context"
	"encoding/json/v2"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/adapter/control"
	"go.tbhb.dev/afakt/internal/adapter/inbound/guestconn"
	shared "go.tbhb.dev/afakt/internal/support/guestconn"
	"go.tbhb.dev/afakt/internal/support/wire"
)

// Exec starts a command and returns its streams, with IDs of their own. The guest
// gets the call at most once. If ctx ends first, the command may still run, and
// then nobody gets its output.
//
//nolint:ireturn // the interface of control.Backend
func (g *Guest) Exec(
	ctx context.Context, params guestv1.ExecParams,
) (guestv1.ExecResult, control.Tunnel, error) {
	if params.Tunnel == nil {
		return guestv1.ExecResult{}, nil, &control.Error{
			Code: guestv1.ErrorCodeInvalidParams, Message: "exec needs a tunnel",
			Data: guestv1.ErrorData{Reason: "invalid_params"},
		}
	}

	exec := g.control.OpenExec(params.Id)
	params.Tunnel = &exec.Tunnel

	result, err := pass[guestv1.ExecResult](ctx, g, "exec", params)
	if err != nil {
		_ = exec.Close()

		return result, nil, err
	}

	return result, tunnel{exec}, nil
}

// Signal sends a signal to a command or to a container's main process.
func (g *Guest) Signal(
	ctx context.Context, params guestv1.SignalParams,
) (guestv1.SignalResult, error) {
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
func (t tunnel) WriteFrame(frame shared.Frame) error {
	var err error

	switch frame.Channel { //nolint:exhaustive // The router refuses the output's channels.
	case shared.Input:
		_, err = t.exec.Write(frame.Payload)
	case shared.EndOfInput:
		err = t.exec.CloseWrite()
	default: // WindowSize
		var size guestv1.TtySize

		size, err = wire.Decode[guestv1.TtySize](frame.Payload)
		if err == nil {
			err = t.exec.Resize(size)
		}
	}

	return err //nolint:wrapcheck // as it is
}

// Close gives up both streams. The command goes on.
func (t tunnel) Close() error { return t.exec.Close() } //nolint:wrapcheck // as it is
