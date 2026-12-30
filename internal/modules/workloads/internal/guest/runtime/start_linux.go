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

	"go.tbhb.dev/afakt/internal/modules/workloads"
)

// StartContainer starts process 1. A missing program is no error here: the container exits with 127. A start with a
// task ID records the process's output, which the host then has to read. It reports false if the same request had
// started it already.
func (w *Workload) StartContainer(ctx context.Context, params workloads.GuestStart) (bool, error) {
	w.mu.Lock()
	defer w.mu.Unlock()

	switch {
	case w.stopped:
		return false, refused(workloads.GuestUnavailable, "shutting_down")
	case w.container == nil || params.Container != w.create.Name:
		return false, refused(workloads.GuestNotFound, "no_such_container")
	case w.main != nil && reflect.DeepEqual(w.start, params):
		main := w.main

		w.mu.Unlock()
		defer w.mu.Lock()

		return false, main.settle(ctx)
	case w.main != nil:
		return false, refused(workloads.GuestFailedPrecondition, "container_started")
	}

	return w.startMain(ctx, params)
}

func (w *Workload) startMain(ctx context.Context, params workloads.GuestStart) (bool, error) {
	switch {
	case (w.create.TTY || w.create.Stdin) && params.TaskID == "":
		return false, refused(workloads.GuestInvalid, "task_id_required")
	case params.Size != nil && !w.create.TTY:
		return false, refused(workloads.GuestInvalid, "no_terminal")
	}

	main := new(running)
	main.id, main.terminal = params.TaskID, w.create.TTY

	creator, err := w.mainIO(ctx, main, params)
	if err != nil {
		return false, err
	}

	w.main, w.start = main, params

	process, err := w.launchMain(ctx, main, creator, params.Size)
	if err != nil {
		return false, err
	}

	w.process = process
	started := time.Now()

	go w.follow(context.WithoutCancel(ctx), main, func() { w.report(main, started) })

	return true, nil
}

// mainIO prepares containerd's IO creator for process 1.
func (w *Workload) mainIO(
	ctx context.Context, main *running, params workloads.GuestStart,
) (cio.Creator, error) {
	if params.TaskID == "" {
		return cio.NullIO, nil
	}

	var input io.Reader
	if w.create.Stdin {
		input = main.takeInput(ctx)
	}

	return main.record(w.Logs, params.TaskID, input)
}

// launchMain launches process 1. A repeated call gets the error too.
//
//nolint:ireturn // The client's interface.
func (w *Workload) launchMain(
	ctx context.Context, main *running, creator cio.Creator, size *workloads.GuestSize,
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
