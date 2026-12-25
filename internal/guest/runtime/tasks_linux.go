// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package runtime

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"

	"github.com/containerd/containerd/v2/client"
	"github.com/containerd/containerd/v2/core/containers"
	"github.com/containerd/containerd/v2/pkg/oci"
	"github.com/containerd/errdefs"
	"github.com/opencontainers/runtime-spec/specs-go"
	"golang.org/x/sys/unix"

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
// The caller holds mu, but start runs without it. Nothing stays of a failed one,
// unless containerd refuses to delete its process.
func (w *Workload) launch(
	ctx context.Context, task *running, start func(context.Context) error,
) error {
	limited, cancel := context.WithCancel(ctx)
	defer cancel()

	w.tasks[task.id], task.cancel = task, cancel
	task.settled, task.ended = make(chan struct{}), make(chan struct{})
	task.deleting = make(chan struct{}, 1)

	w.starts.Add(1)
	w.mu.Unlock()

	defer func() {
		w.mu.Lock()
		close(task.settled) // Who waited and then takes mu sees what the caller sets.
	}()

	task.failed = start(limited)

	w.starts.Done() // Stop reads failed now. Deleting the process can take 10 seconds.

	if task.failed != nil {
		w.forget(context.WithoutCancel(ctx), task)
	}

	return task.failed
}

// forget deletes what's left of a task that has ended, and then frees its ID,
// once no signal is on its way to it. If containerd refuses, it still has the ID,
// and so does the task. containerd's record of a process 1 that ran stays until
// the shutdown. A failed start and Stop can both do this to the same task, one
// after the other: once its ID is free, its files can be another's.
func (w *Workload) forget(ctx context.Context, task *running) {
	task.deleting <- struct{}{}
	defer func() { <-task.deleting }()

	w.mu.Lock()
	known := w.tasks[task.id] == task
	w.mu.Unlock()

	if !known {
		return
	}

	var err error
	if task.Process != nil && (task.failed != nil || !w.isMain(task)) {
		_, err = task.Delete(ctx)
	}

	task.discard()

	if err != nil && !errdefs.IsNotFound(err) {
		slog.Warn("containerd didn't delete a process", "task", task.id, "error", err)

		return
	}

	w.mu.Lock()
	defer w.mu.Unlock()

	for task.signals > 0 {
		w.signaled.Wait()
	}

	delete(w.tasks, task.id)

	if task == w.main && task.failed != nil {
		w.main = nil // It can start again.
	}
}

// isMain reports whether task is process 1.
func (w *Workload) isMain(task *running) bool {
	w.mu.Lock()
	defer w.mu.Unlock()

	return task == w.main
}

// Signal signals process 1 or the first process of a command. If that still
// starts, Signal waits for it. It also works after Stop. Once the signal is on
// its way, Signal waits for containerd's answer, also after ctx has ended.
func (w *Workload) Signal(
	ctx context.Context, params guestv1.SignalParams,
) (guestv1.SignalResult, error) {
	var result guestv1.SignalResult

	if !params.Signal.Valid() { // The typed decode lets any name through.
		return result, refused(guestv1.ErrorCodeInvalidParams, "bad_signal")
	}

	task, missing := w.find(params)
	if task == nil {
		return result, missing
	}

	err := task.settle(ctx)

	switch {
	case err == nil || errors.Is(err, errLingers):
	case ctx.Err() != nil:
		return result, err
	default: // The failed start left no process.
		return result, missing
	}

	if !w.reserve(task) { // It has ended since then.
		return result, missing
	}
	defer w.release(task)

	// Cut off, it could still arrive once another process has the ID.
	err = task.Kill(context.WithoutCancel(ctx), unix.SignalNum("SIG"+string(params.Signal)))
	if err != nil && !errdefs.IsNotFound(err) { // It's not found once it has ended.
		return result, fmt.Errorf("signal the process: %w", err)
	}

	return result, nil
}

// reserve keeps the ID of a task from other processes until release. It returns
// false if the ID is free already.
func (w *Workload) reserve(task *running) bool {
	w.mu.Lock()
	defer w.mu.Unlock()

	if task != w.main && task != w.tasks[task.id] {
		return false
	}

	task.signals++

	return true
}

func (w *Workload) release(task *running) {
	w.mu.Lock()
	defer w.mu.Unlock()

	task.signals--

	w.signaled.Broadcast()
}

// find returns the task to signal, or nil, and the refusal for when it has no
// process.
func (w *Workload) find(params guestv1.SignalParams) (*running, error) {
	w.mu.Lock()
	defer w.mu.Unlock()

	switch {
	case params.Container == nil && value(params.TaskId) == "":
		return nil, refused(guestv1.ErrorCodeInvalidParams, "invalid_params")
	case params.Container == nil:
		return w.tasks[value(params.TaskId)], refused(guestv1.ErrorCodeNotFound, "no_such_task")
	case w.container == nil || *params.Container != w.create.Name:
		return nil, refused(guestv1.ErrorCodeNotFound, "no_such_container")
	default:
		return w.main, refused(guestv1.ErrorCodeFailedPrecondition, "container_not_running")
	}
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
