// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package runtime

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"reflect"
	"slices"

	"github.com/containerd/containerd/v2/client"
	"github.com/containerd/containerd/v2/core/containers"
	"github.com/containerd/containerd/v2/pkg/oci"
	"github.com/containerd/errdefs"
	"github.com/opencontainers/runtime-spec/specs-go"
	"golang.org/x/sys/unix"

	"go.tbhb.dev/afakt/internal/modules/workloads"
)

// Exec starts a command beside process 1, and records its output from the start. A missing program is no error here:
// the command exits with 127. It reports false if the same request had started the command already.
func (w *Workload) Exec(ctx context.Context, params workloads.GuestCommand) (bool, error) {
	w.mu.Lock()
	defer w.mu.Unlock()

	known := w.tasks[params.ID]

	switch {
	case ctx.Err() != nil: // After this, Cancel finds the command.
		return false, fmt.Errorf("start the command: %w", ctx.Err())
	case w.stopped:
		return false, refused(workloads.GuestUnavailable, "shutting_down")
	case w.container == nil || cmp.Or(params.Container, w.create.Name) != w.create.Name:
		return false, refused(workloads.GuestNotFound, "no_such_container")
	case known != nil && reflect.DeepEqual(known.command, &params):
		w.mu.Unlock()
		defer w.mu.Lock()

		return false, known.settle(ctx)
	case w.process == nil:
		return false, refused(workloads.GuestFailedPrecondition, "container_not_running")
	case known != nil:
		return false, refused(workloads.GuestAlreadyExists, "task_exists")
	}

	//nolint:exhaustruct_v5 // The rest is set later.
	command := &running{id: params.ID, terminal: params.TTY, command: &params}
	main := w.process

	err := w.launch(ctx, command, func(ctx context.Context) error {
		return w.startExec(ctx, main, command, params)
	})
	if err != nil {
		return false, fmt.Errorf("start the command: %w", err)
	}

	go w.follow(context.WithoutCancel(ctx), command, command.drain)

	return true, nil
}

// Task is the command or process 1 with this ID, with its output from offset on, counted across both outputs. A
// negative offset asks for no output. It waits for a start that still runs.
func (w *Workload) Task(
	ctx context.Context,
	taskID string,
	offset int64,
) (workloads.GuestTask, error) {
	w.mu.Lock()
	task := w.tasks[taskID]
	w.mu.Unlock()

	missing := refused(workloads.GuestNotFound, "no_such_task")
	if task == nil || taskID == "" {
		return workloads.GuestTask{}, missing
	}

	err := task.settle(ctx)

	switch {
	case err == nil || errors.Is(err, errLingers):
	case ctx.Err() != nil:
		return workloads.GuestTask{}, err
	default: // The failed start left no process.
		return workloads.GuestTask{}, missing
	}

	found := workloads.GuestTask{Process: task, Output: nil}
	if offset < 0 {
		return found, nil
	}

	output, err := task.attach(uint64(offset))
	if err != nil {
		return workloads.GuestTask{}, err
	}

	found.Output = output

	return found, nil
}

// Cancel kills the process group of a canceled exec's command. As with SignalTask, once the command has ended, what
// it left running goes on. The context of that exec has ended already, so a command that isn't here yet never
// starts. It returns at once.
func (w *Workload) Cancel(taskID string) {
	go func() {
		w.mu.Lock()
		command := w.tasks[taskID]
		w.mu.Unlock()

		if command == nil || command.command == nil {
			return
		}

		command.cancel()
		<-command.settled

		err := command.signal(unix.SIGKILL, unix.PIDFD_SIGNAL_PROCESS_GROUP)
		// ast-grep-ignore: fault-handling-002 -- A cancel has no caller left to hear of it.
		if err != nil {
			slog.Warn("a canceled command may still run", "task", command.id, "error", err)
		}
	}()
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

// forget deletes what containerd keeps of a task that has ended, and closes its handle. If containerd refuses, it
// keeps both. containerd's record of a process 1 that ran stays until the shutdown. A failed start and Stop can
// both do this to the same task, one after the other. A task whose start failed frees its ID; any other stays, so
// that the host can still ask for its exit and output.
func (w *Workload) forget(ctx context.Context, task *running) {
	task.deleting <- struct{}{}
	defer func() { <-task.deleting }()

	w.mu.Lock()
	known := w.tasks[task.id] == task && !task.deleted
	w.mu.Unlock()

	if !known {
		return
	}

	var err error
	if task.Process != nil && (task.failed != nil || !w.isMain(task)) {
		_, err = task.Delete(ctx)
	}

	task.release()

	// ast-grep-ignore: fault-handling-002 -- The task keeps its record, and Stop tries again.
	if err != nil && !errdefs.IsNotFound(err) {
		slog.Warn("containerd didn't delete a process", "task", task.id, "error", err)

		return
	}

	w.mu.Lock()
	defer w.mu.Unlock()

	task.deleted = true

	_ = task.handle.Close() // It's an error without one.

	if task.failed == nil {
		return
	}

	delete(w.tasks, task.id)

	if task == w.main {
		w.main = nil // It can start again.
	}
}

// isMain reports whether task is process 1.
func (w *Workload) isMain(task *running) bool {
	w.mu.Lock()
	defer w.mu.Unlock()

	return task == w.main
}

// SignalContainer signals process 1 of the container. If it still starts, SignalContainer waits for it. It also
// works after Stop, and does nothing once the process has ended.
func (w *Workload) SignalContainer(
	ctx context.Context, name string, signal workloads.GuestSignal,
) error {
	w.mu.Lock()
	known, main := w.container != nil && name == w.create.Name, w.main
	w.mu.Unlock()

	if !known {
		return refused(workloads.GuestNotFound, "no_such_container")
	}

	return w.signal(
		ctx,
		main,
		refused(workloads.GuestFailedPrecondition, "container_not_running"),
		signal,
	)
}

// SignalTask signals a command and what that started, unless it left the command's process group, or process 1. It
// waits for a start as SignalContainer does, and does nothing once the task has ended.
func (w *Workload) SignalTask(
	ctx context.Context,
	taskID string,
	signal workloads.GuestSignal,
) error {
	w.mu.Lock()
	task := w.tasks[taskID]
	w.mu.Unlock()

	if taskID == "" { // Process 1 can be without one, and nothing names it then.
		task = nil
	}

	return w.signal(ctx, task, refused(workloads.GuestNotFound, "no_such_task"), signal)
}

// signal signals a task, or returns missing if it has no process.
func (w *Workload) signal(
	ctx context.Context, task *running, missing error, name workloads.GuestSignal,
) error {
	signal := unix.SignalNum("SIG" + string(name))

	switch {
	case signal == 0:
		return refused(workloads.GuestInvalid, "bad_signal")
	case task == nil:
		return missing
	}

	err := task.settle(ctx)

	switch {
	case err == nil || errors.Is(err, errLingers):
	case ctx.Err() != nil:
		return err
	default: // The failed start left no process.
		return missing
	}

	err = task.signal(signal, w.reach(task, signal))
	if err != nil {
		return fmt.Errorf("signal the process: %w", err)
	}

	return nil
}

// reach returns the flags for a signal. As from a terminal, INT is for the whole
// process group. Process 1 decides itself how its children end otherwise, and a
// new window size is only for the first process.
func (w *Workload) reach(task *running, signal unix.Signal) int {
	if signal == unix.SIGINT || signal != unix.SIGWINCH && !w.isMain(task) {
		return unix.PIDFD_SIGNAL_PROCESS_GROUP
	}

	return 0
}

// startExec has containerd start a command, and its output recorded.
func (w *Workload) startExec(
	ctx context.Context, main client.Task, command *running, params workloads.GuestCommand,
) error {
	spec, err := w.container.Spec(ctx)
	if err != nil {
		return err //nolint:wrapcheck // Exec adds what was being done.
	}

	err = w.describe(ctx, spec, params)
	if err != nil {
		return err
	}

	creator, err := command.record(w.Logs, params.ID, command.takeInput(ctx))
	if err != nil {
		return err
	}

	// This starts nothing yet. Cut off, it could leave a record in containerd.
	lasting := context.WithoutCancel(ctx)

	command.Process, err = main.Exec(lasting, params.ID, spec.Process, creator)
	if err != nil {
		return err //nolint:wrapcheck // Exec adds what was being done.
	}

	return begin(ctx, command, nil)
}

// describe turns process 1 of the spec into the command, with the limits of the
// container. It's the run user's, also beside a process 1 of another user.
func (w *Workload) describe(
	ctx context.Context,
	spec *oci.Spec,
	params workloads.GuestCommand,
) error {
	command, process := w.create, spec.Process
	command.Hold, command.TTY = false, false
	command.Args, command.Security.Main = params.Args, w.create.Security.Exec
	command.WorkingDir = cmp.Or(params.Dir, w.create.WorkingDir, "/")
	command.Env = slices.Concat(w.create.Env, params.Env)

	process.User = specs.User{UID: user, GID: user} //nolint:exhaustruct_v5 // The groups follow.
	process.Terminal = params.TTY

	if size := params.Size; process.Terminal && size != nil {
		process.ConsoleSize = &specs.Box{Height: uint(size.Height), Width: uint(size.Width)}
	}

	return mainProcess(command)(ctx, nil, new(containers.Container), spec)
}
