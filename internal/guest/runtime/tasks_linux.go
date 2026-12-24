// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package runtime

import (
	"cmp"
	"context"
	"fmt"
	"slices"

	"github.com/containerd/containerd/v2/client"
	"github.com/containerd/containerd/v2/core/containers"
	"github.com/containerd/containerd/v2/pkg/oci"
	"github.com/opencontainers/runtime-spec/specs-go"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
)

// Exec starts a command beside process 1, and Serve gets its streams. A missing
// program is no error here: the command exits with 127.
func (w *Workload) Exec(
	ctx context.Context, params guestv1.ExecParams,
) (guestv1.ExecResult, error) {
	w.mu.Lock()
	defer w.mu.Unlock()

	result, name := guestv1.ExecResult{ExecId: params.Id, Started: false}, w.create.Name

	switch {
	case w.stopped:
		return result, refused(guestv1.ErrorCodeUnavailable, "shutting_down")
	case w.container == nil || *cmp.Or(params.Container, &name) != name:
		return result, refused(guestv1.ErrorCodeNotFound, "no_such_container")
	case w.process == nil:
		return result, refused(guestv1.ErrorCodeFailedPrecondition, "container_not_running")
	case params.Tunnel == nil:
		return result, refused(guestv1.ErrorCodeInvalidParams, "tunnel_required")
	case w.tasks[params.Id] != nil:
		return result, refused(guestv1.ErrorCodeAlreadyExists, "task_exists")
	}

	//nolint:exhaustruct_v5 // The rest is set later.
	command := &running{id: params.Id, tunnel: params.Tunnel, terminal: value(params.Tty)}
	main := w.process

	err := w.launch(ctx, command, func(ctx context.Context) error {
		return w.startExec(ctx, main, command, params)
	})
	if err != nil {
		return result, fmt.Errorf("start the command: %w", err)
	}

	go w.follow(context.WithoutCancel(ctx), command, command.drain)

	return guestv1.ExecResult{ExecId: params.Id, Started: true}, nil
}

// launch reserves the task's ID and runs start, which Stop cancels and waits for.
// The caller holds mu, but start runs without it. Nothing stays of a failed one.
func (w *Workload) launch(
	ctx context.Context, task *running, start func(context.Context) error,
) error {
	limited, cancel := context.WithCancel(ctx)
	defer cancel()

	w.tasks[task.id], task.ended, task.cancel = task, make(chan struct{}), cancel
	w.starts.Add(1)

	w.mu.Unlock()
	defer w.mu.Lock()

	err := start(limited)

	w.starts.Done() // The process runs or has ended. Deleting it can take 10 seconds.

	if err != nil {
		w.forget(context.WithoutCancel(ctx), task)
	}

	return err
}

// forget deletes what's left of a task that has ended, and then frees its ID.
// containerd's record of process 1 stays until the shutdown.
func (w *Workload) forget(ctx context.Context, task *running) {
	if task != w.main && task.Process != nil {
		_, _ = task.Delete(ctx)
	}

	task.discard()

	w.mu.Lock()
	defer w.mu.Unlock()

	delete(w.tasks, task.id)
}

// startExec has containerd start a command, and its output recorded.
func (w *Workload) startExec(
	ctx context.Context, main client.Task, command *running, params guestv1.ExecParams,
) error {
	spec, err := w.container.Spec(ctx)
	if err != nil {
		return err //nolint:wrapcheck // Exec adds what was being done.
	}

	err = w.describe(ctx, spec, params)
	if err != nil {
		return err
	}

	creator, err := command.record(w.Logs, params.Id, command.takeInput(ctx))
	if err != nil {
		return err
	}

	// This starts nothing yet. Cut off, it could leave a record in containerd.
	lasting := context.WithoutCancel(ctx)

	command.Process, err = main.Exec(lasting, params.Id, spec.Process, creator)
	if err != nil {
		return err //nolint:wrapcheck // Exec adds what was being done.
	}

	command.exited, err = begin(ctx, command.Process)

	return err
}

// describe turns process 1 of the spec into the command, with the limits of the
// container. It's the run user's, also beside a process 1 of another user.
func (w *Workload) describe(ctx context.Context, spec *oci.Spec, params guestv1.ExecParams) error {
	command, process := w.create, spec.Process
	command.Hold, command.Args, command.Security.Main = false, &params.Command.Args, &w.create.Security.Exec
	command.WorkingDir = new(cmp.Or(value(params.Command.Dir), value(w.create.WorkingDir), "/"))
	command.Env = new(slices.Concat(value(w.create.Env), value(params.Command.Env)))

	process.User = specs.User{UID: user, GID: user} //nolint:exhaustruct_v5 // The groups follow.
	process.Terminal = value(params.Tty)

	if size := params.TtySize; process.Terminal && size != nil {
		process.ConsoleSize = &specs.Box{Height: uint(size.Height), Width: uint(size.Width)}
	}

	return mainProcess(command)(ctx, nil, new(containers.Container), spec)
}
