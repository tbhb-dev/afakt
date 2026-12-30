// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package runtime

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"slices"
	"syscall"
	"time"

	"github.com/containerd/containerd/v2/client"
	"github.com/containerd/containerd/v2/pkg/cio"
	"github.com/containerd/containerd/v2/pkg/oci"
	"github.com/containerd/errdefs"
	"golang.org/x/sys/unix"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/guest/hostconn"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/guest/tasklog"
)

// The containers of a checkout. A container's name is a DNS label, which can't
// have a dot.
const copyContainer, verifyContainer = "afakt.checkout", "afakt.verify"

// maxDiagnostics is the most bytes of what a checkout printed that its error has.
const maxDiagnostics = 2 << 10

// checkoutEnv is what the checkout's programs get on top of the workload's
// variables. The first three are what the host sets for its own copy. No
// configuration from the image can add hooks or change the files' content.
func checkoutEnv() []string {
	return []string{
		"GIT_LFS_SKIP_SMUDGE=1", "GIT_TERMINAL_PROMPT=0", "LC_ALL=C",
		"GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_COUNT=0",
	}
}

// checkoutTask is a checkout's log and its streams.
type checkoutTask struct {
	input   *bundleInput
	printed *diagnostics
	log     *tasklog.Log
	reader  *tasklog.Reader
	folder  string // of the log and the pipes
	serve   func()
	served  chan struct{} // closes once the streams have ended
	serving bool
}

// newCheckoutTask makes the log of a checkout, in a folder that no task's ID can
// name, because it starts with a dot.
func (w *Workload) newCheckoutTask(
	params guestv1.WorkspaceCheckoutParams, stop context.CancelCauseFunc,
) (*checkoutTask, error) {
	folder, err := os.MkdirTemp(w.Logs, ".checkout-")
	if err != nil {
		return nil, fmt.Errorf("make a folder for the output: %w", err)
	}

	log, err := tasklog.Create(folder, params.Id)

	var reader *tasklog.Reader
	if err == nil {
		reader, err = log.Attach(0)
	}

	if err != nil {
		return nil, errors.Join(fmt.Errorf("record the output: %w", err), os.RemoveAll(folder))
	}

	input := new(bundleInput)
	input.stop, input.left, input.ended = stop, params.Size, make(chan struct{})
	task := new(checkoutTask)
	task.input, task.printed, task.served = input, new(diagnostics), make(chan struct{})
	task.log, task.reader, task.folder = log, reader, folder
	task.serve = func() {
		task.serving = true

		go func() {
			defer close(task.served)

			err := w.Serve(
				params.Id,
				params.Tunnel,
				&hostconn.Task{Process: task.input, Output: reader},
			)
			if err != nil {
				slog.Warn("the streams of a checkout ended early", "task", params.Id, "error", err)
			}
		}()
	}

	return task, nil
}

// creator has containerd put a script's output into the log. input can be nil.
func (t *checkoutTask) creator(input io.Reader) cio.Creator {
	record := func(stream tasklog.Stream) io.Writer {
		return recorder{io.MultiWriter(t.printed, t.log.Writer(stream)), t.log}
	}

	return cio.NewCreator(
		cio.WithStreams(input, record(tasklog.Stdout), record(tasklog.Stderr)),
		cio.WithFIFODir(t.folder),
	)
}

// finish ends the streams, with status as the exit code if it's known, and
// deletes the log once they have ended. It waits a moment for that.
func (t *checkoutTask) finish(status int, known bool) {
	t.log.Close()

	if known {
		t.input.code = &status
	}

	close(t.input.ended)

	if !t.serving {
		close(t.served)
	}

	removed := make(chan struct{})

	go func() {
		defer close(removed)

		<-t.served

		err := errors.Join(t.log.Remove(), os.RemoveAll(t.folder))
		if err != nil {
			slog.Warn("a checkout left its log", "error", err)
		}
	}()

	select {
	case <-removed:
	case <-time.After(outputWait): // A host that doesn't read holds the streams open.
	}
}

// newScript is the process of a step that's about to start.
func newScript(name string) *running {
	script := new(running)
	script.id, script.ended = name, make(chan struct{})

	return script
}

// checkoutSteps runs the script that checks out, and then the one that verifies
// the result. It returns the exit status of the last one that ran.
func (w *Workload) checkoutSteps(
	ctx context.Context, params guestv1.WorkspaceCheckoutParams, task *checkoutTask,
) (int, error) {
	args := func(script string) []string {
		return []string{
			"/bin/sh", "-c", script, "sh", inWorkspace, string(params.Format), params.Commit,
		}
	}
	script := newScript(copyContainer)
	task.input.script = script
	input := script.takeInput(ctx)

	status, err := w.step(ctx, copyContainer, args(beforeScript+repositoryScript),
		script, task, input, task.serve)

	task.input.drop()

	if err != nil || status != 0 {
		return status, err
	}

	check := newScript(verifyContainer)

	return w.step(ctx, verifyContainer, args(verifyScript), check, task, nil, func() {})
}

// stepSpec is a container of the checkout: the image and the workspace as in the
// container that the host created, and args as a command of exec there.
func (w *Workload) stepSpec(args []string) []oci.SpecOpts {
	command := w.create // Nothing changes it once the container is there.
	command.Hold, command.Tty = false, false
	command.Args, command.Security.Main = &args, &w.create.Security.Exec
	command.WorkingDir = new("/")
	command.Env = new(slices.Concat(value(w.create.Env), checkoutEnv()))

	return append(
		containerSpec(w.Root),
		oci.WithEnv(value(w.create.ImageEnv)), oci.WithUIDGID(user, user), mainProcess(command),
	)
}

// step runs args as process 1 of a new container. The container has its own
// process IDs, so the kernel ends all that the script leaves behind before it
// reports the script's end. step returns the exit status once containerd has
// deleted the process and the container. It calls started once the script runs.
func (w *Workload) step(
	ctx context.Context, name string, args []string, script *running,
	task *checkoutTask, input io.Reader, started func(),
) (int, error) {
	// Cut off, containerd would clean up beside the caller.
	lasting := context.WithoutCancel(ctx)

	container, err := w.Daemon.NewContainer(lasting, name, client.WithNewSpec(w.stepSpec(args)...))
	if err != nil {
		return 0, fmt.Errorf("create the container %q: %w", name, err)
	}

	var status int

	script.Process, err = container.NewTask(lasting, task.creator(input))
	if err != nil {
		err = fmt.Errorf("make the process of %q: %w", name, err)
	} else {
		status, err = runToEnd(ctx, script, task, started)
		_, gone := script.Delete(lasting)
		err = errors.Join(err, undeleted("process", name, gone))

		script.discard()
		_ = script.handle.Close() // It's an error without one.
	}

	return status, errors.Join(err, undeleted("container", name, container.Delete(lasting)))
}

// undeleted is the error of a part of a step that containerd didn't delete.
func undeleted(part, name string, err error) error {
	if err == nil || errdefs.IsNotFound(err) {
		return nil
	}

	return fmt.Errorf("delete the %s of %q: %w", part, name, err)
}

// runToEnd starts a script's process, waits for its end, which the end of ctx
// brings about, and returns its exit status.
func runToEnd(
	ctx context.Context, script *running, task *checkoutTask, started func(),
) (int, error) {
	err := begin(ctx, script, nil)
	if err != nil {
		return 0, fmt.Errorf("start %q: %w", script.id, err)
	}

	started()

	go script.await(script.exited)

	select {
	case <-script.ended:
	case <-ctx.Done():
		limited, cancel := context.WithTimeout(context.WithoutCancel(ctx), startLimit)
		defer cancel()

		_ = script.signal(syscall.SIGKILL, unix.PIDFD_SIGNAL_PROCESS_GROUP)

		err := kill(limited, script.Process)
		if err != nil {
			return 0, fmt.Errorf("end %q: %w: %w", script.id, errLingers, err)
		}

		<-script.ended
	}

	task.drain(ctx, script)

	if script.code == nil {
		return 0, fmt.Errorf("wait for %q: %w", script.id, errLingers)
	}

	return *script.code, nil
}

// drain waits for the rest of an ended script's output. After the end of ctx it
// waits only a moment: then a host that doesn't read loses the rest, and so does
// a pipe that nobody closes.
func (t *checkoutTask) drain(ctx context.Context, script *running) {
	drained := make(chan struct{})

	go func() { defer close(drained); script.IO().Wait() }()

	for _, giveUp := range []func(){
		t.reader.Close,     // The log then waits for no reader.
		script.IO().Cancel, // And this closes the pipes.
	} {
		select {
		case <-drained:
			return
		case <-ctx.Done():
		}

		select {
		case <-drained:
			return
		case <-time.After(outputWait):
			giveUp()
		}
	}

	<-drained
}
