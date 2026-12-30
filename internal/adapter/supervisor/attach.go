// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisor

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/adapter/control"
	"go.tbhb.dev/afakt/internal/adapter/inbound/guestconn"
)

// mainTask is the ID of the main process, and the name of its container.
const mainTask = "main"

// How far a main process that waits for Attach has got.
const (
	unclaimed int32 = iota
	starting        // a client has attached, and the guest hasn't answered
	started
	failed // it never runs
	exited
)

// mainProcess is a main process that waits for Attach. One that Start starts
// stays unclaimed.
type mainProcess struct {
	state      atomic.Int32
	settled    chan struct{} // closes when the state is past starting
	failure    error         // of a failed start; set before settled closes
	outputDone chan struct{} // closes when the attach call's connection is done
}

// settle ends starting, and reports whether it did. The first result counts, so
// an exit stays if the answer to the start comes later.
func (m *mainProcess) settle(state int32, failure error) bool {
	if !m.state.CompareAndSwap(starting, state) {
		m.state.CompareAndSwap(started, state)

		return false
	}

	m.failure = failure
	close(m.settled)

	return true
}

// wait returns once no start runs, with the error of one that failed.
func (m *mainProcess) wait(ctx context.Context) error {
	if m.state.Load() == unclaimed {
		return nil
	}

	select {
	case <-m.settled:
		return m.failure
	case <-ctx.Done():
		return fmt.Errorf("wait for the start of the main process: %w", ctx.Err())
	}
}

// MainOutputDone closes when the router has sent the main process's output and
// status or the attachment ends early. It is nil for a start without Attach.
func (g *Guest) MainOutputDone() <-chan struct{} {
	if g.config.OnAttach == nil {
		return nil
	}

	return g.main.outputDone
}

// Attach starts the main process if it waits for that, and returns its streams.
// It works once. The result is the state before the start, so the exit code is
// only in the stream. If ctx ends first, the process still starts, and nobody
// gets its output.
//
//nolint:ireturn // the interface of control.Backend
func (g *Guest) Attach(
	ctx context.Context, params guestv1.AttachParams,
) (guestv1.AttachResult, control.Tunnel, error) {
	before := guestv1.AttachResult{NextOffset: 0, Exited: false}
	offset := params.Tunnel.Offset

	if params.TaskId != mainTask || offset != nil && *offset != 0 {
		return before, nil, refusal(guestv1.ErrorCodeFailedPrecondition, "not_attachable",
			"only the first client can attach, to a main process that waits for it")
	}

	if params.TtySize != nil && !g.config.Create.Tty {
		return before, nil, refusal(guestv1.ErrorCodeInvalidParams, "invalid_params",
			"tty_size requires a container with a terminal")
	}

	if !g.claim() {
		return before, nil, refusal(guestv1.ErrorCodeFailedPrecondition, "not_attachable",
			"only the first client can attach, to a main process that waits for it")
	}

	exec := g.control.OpenExec(mainTask)
	streams := attachedTunnel{tunnel{exec}, sync.OnceFunc(func() { close(g.main.outputDone) })}

	// Runs until the session ends.
	go g.startMain(context.WithoutCancel(ctx), exec.Tunnel, params.TtySize)

	err := g.main.wait(ctx)
	if err != nil {
		_ = streams.Close()

		return before, nil, err
	}

	return before, streams, nil
}

type attachedTunnel struct {
	tunnel

	finish func()
}

func (t attachedTunnel) Close() error {
	defer t.finish()

	return errors.Join(t.tunnel.Close())
}

// claim reports whether its caller is the one that starts the main process.
func (g *Guest) claim() bool {
	if g.config.OnAttach == nil || !g.main.state.CompareAndSwap(unclaimed, starting) {
		return false
	}

	allowed := g.config.OnAttach()
	if !allowed {
		g.main.settle(failed, nil)
	}

	return allowed
}

// startMain sends the only container.start. If the guest refuses it, the guest is
// of no use anymore. The end of the session has a reason of its own.
func (g *Guest) startMain(ctx context.Context, tunnel guestv1.ExecTunnel, size *guestv1.TtySize) {
	//nolint:exhaustruct_v5 // no _meta
	err := g.control.Call(ctx, "container.start", guestv1.ContainerStartParams{
		Name: g.config.Create.Name, TaskId: new(mainTask), TtySize: size, Tunnel: &tunnel,
	}, nil)
	if err == nil {
		g.ran()
		g.main.settle(started, nil)

		return
	}

	translated := containerError(err)
	if errors.Is(translated, errImageTooOld) {
		translated = refusal(guestv1.ErrorCodeFailedPrecondition, "image_too_old",
			errImageTooOld.Error())
	}

	if g.main.settle(failed, translated) && !errors.Is(err, guestconn.ErrSessionEnded) {
		g.end(fmt.Errorf("container did not start: %w", containerError(err)))
	}
}
