// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build darwin || linux

package vmprovider

import (
	"context"
	"errors"
	"io"
	"os"
	"time"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/adapter/control"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

// Attached is a new workload whose main process this command waits for. It is
// that process's [port.Process] once [Attached.Follow] has been called.
type Attached struct {
	*task

	started chan struct{} // Closes once the main process has started, or can't.
	life    *os.File      // The supervisor reads the other end, which ends when we exit.
}

// Run launches a workload for a command that waits for its main process. Without
// a command in spec, that's the image's own one, because a held container would
// never end. First, it removes what the dead callers of earlier runs left.
func (p Provider) Run(
	ctx context.Context, spec workload.WorkloadSpec, client Client,
) (*Attached, error) {
	life, lifeEnd, err := os.Pipe()
	if err != nil {
		return nil, errors.Join(err)
	}
	// Only the supervisor may hold this end.
	defer func() { _ = life.Close() }()

	p.client, p.life = &client, life
	p.discardAbandoned()

	spec.ImageCommand = len(spec.Command) == 0

	launched, err := p.Launch(ctx, spec)
	handle, ok := launched.(*guest)

	if !ok {
		return nil, errors.Join(err, lifeEnd.Close())
	}

	return handle.attach(lifeEnd, spec.Streams.Terminal != ""), nil
}

// attach returns the main process, which starts with [Attached.Follow].
func (g *guest) attach(life *os.File, tty bool) *Attached {
	proc := g.newTask()
	proc.tty, proc.target.Container = tty, new(mainName)

	return &Attached{task: proc, started: make(chan struct{}), life: life}
}

// Follow starts the main process, once, and returns once it has started or with
// the reason why not. Copying its output goes on until it ends, or ctx does. An
// error is a [workload.ErrNotStarted] if the process certainly didn't run.
func (a *Attached) Follow(
	ctx context.Context, size *workload.TerminalSize, out, stderr io.Writer,
) error {
	defer close(a.started)

	var params guestv1.AttachParams

	params.TaskId, params.Tunnel = mainName, *control.TunnelIDs()
	if size != nil {
		params.TtySize = new(ttySize(*size))
	}

	err := a.open(ctx, "attach", params, out, stderr)
	if err != nil { // Otherwise, the copy of the output sets both.
		a.err = err
		close(a.done)

		if !errors.Is(err, errMayHaveRun) {
			err = unstarted{err}
		}
	}

	return err
}

// unstarted reads as its cause, and is a [workload.ErrNotStarted] too.
type unstarted struct{ error }

func (u unstarted) Unwrap() []error { return []error{u.error, workload.ErrNotStarted} }

// Close closes the pipe that tells the supervisor that its command is there. A
// process that goes on after its wait has to call it.
func (a *Attached) Close() error { return errors.Join(a.life.Close()) }

// Signal gives a main process that still starts a moment for that.
func (a *Attached) Signal(sig workload.Signal) error {
	select {
	case <-a.started:
	case <-time.After(answerLimit):
	}

	return a.task.Signal(sig)
}

// Remove stops the workload and deletes its folder. After a normal exit, the
// supervisor shuts the guest down and removes the files itself for --rm.
func (a *Attached) Remove(ctx context.Context) error {
	select {
	case <-a.done:
		if a.err == nil && a.g.remove && a.g.exited(resultLimit) {
			return a.g.filesLeft(a.g.left)
		}
	default:
	}

	return a.g.Kill(ctx)
}
