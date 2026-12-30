// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package runtime

import (
	"context"
	"fmt"
	"io"
	"reflect"
	"time"

	"github.com/containerd/containerd/v2/client"
	"github.com/containerd/containerd/v2/pkg/cio"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/guest/hostconn"
)

// ContainerStart starts process 1. A missing program is no error here: the
// container exits with 127. With a tunnel, Serve gets its streams.
//
//nolint:cyclop // One case for each refusal.
func (w *Workload) ContainerStart(
	ctx context.Context, params guestv1.ContainerStartParams,
) (guestv1.ContainerStartResult, error) {
	w.mu.Lock()
	defer w.mu.Unlock()

	var result guestv1.ContainerStartResult // of a refusal and of a repeat

	params.UnderscoreMeta = nil

	switch {
	case w.stopped:
		return result, refused(guestv1.ErrorCodeUnavailable, "shutting_down")
	case w.container == nil || params.Name != w.create.Name:
		return result, refused(guestv1.ErrorCodeNotFound, "no_such_container")
	case w.main != nil && reflect.DeepEqual(w.start, params):
		main := w.main

		w.mu.Unlock()
		defer w.mu.Lock()

		return result, main.settle(ctx)
	case w.main != nil:
		return result, refused(guestv1.ErrorCodeFailedPrecondition, "container_started")
	case w.checkout.running():
		return result, refused(guestv1.ErrorCodeFailedPrecondition, "checkout_running")
	case w.checkout.failed():
		return result, refused(guestv1.ErrorCodeFailedPrecondition, "checkout_blocked")
	case (w.create.Tty || w.create.Stdin) && params.Tunnel == nil:
		return result, refused(guestv1.ErrorCodeInvalidParams, "tunnel_required")
	case params.TtySize != nil && !w.create.Tty:
		return result, refused(guestv1.ErrorCodeInvalidParams, "no_terminal")
	}

	//nolint:exhaustruct_v5 // The rest is set later.
	main := &running{id: value(params.TaskId), tunnel: params.Tunnel, terminal: w.create.Tty}

	creator, err := w.mainIO(ctx, main, params)
	if err != nil {
		return result, err
	}

	// A failed start resets main, but no checkout may follow it.
	w.main, w.start, w.started = main, params, true

	process, err := w.launchMain(ctx, main, creator, params.TtySize)
	if err != nil {
		return result, err
	}

	w.process = process
	end := guestv1.ContainerExitedParams{
		Name: params.Name, RequestId: hostconn.RequestID(ctx), Reason: guestv1.ExitReasonExited,
		Code: nil, StartedAtMs: new(int(time.Now().UnixMilli())), FinishedAtMs: 0,
	}

	go w.follow(context.WithoutCancel(ctx), main, func() { w.report(main, end) })

	return guestv1.ContainerStartResult{Started: true}, nil
}

// mainIO prepares containerd's IO creator for process 1.
func (w *Workload) mainIO(
	ctx context.Context, main *running, params guestv1.ContainerStartParams,
) (cio.Creator, error) {
	if params.Tunnel == nil {
		return cio.NullIO, nil
	}

	var input io.Reader
	if w.create.Stdin {
		input = main.takeInput(ctx)
	}

	return main.record(w.Logs, value(params.TaskId), input)
}

// launchMain launches process 1. A repeated call gets the error too.
//
//nolint:ireturn // The client's interface.
func (w *Workload) launchMain(
	ctx context.Context, main *running, creator cio.Creator, size *guestv1.TtySize,
) (client.Task, error) {
	var process client.Task

	err := w.launch(ctx, main, func(ctx context.Context) error {
		var err error

		// Cut off, containerd would clean up beside the caller.
		process, err = w.container.NewTask(context.WithoutCancel(ctx), creator)
		if err == nil {
			main.Process = process
			err = begin(ctx, main, size)
		}

		if err != nil {
			return fmt.Errorf("start process 1: %w", err)
		}

		return nil
	})

	return process, err
}
