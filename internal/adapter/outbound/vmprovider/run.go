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

// Run launches a workload for a command that waits for its main process.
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

	launched, err := p.Launch(ctx, spec)
	handle, ok := launched.(*guest)

	if !ok {
		return nil, errors.Join(err, lifeEnd.Close())
	}

	// A lost workload keeps its disks, unless the caller wants none of them.
	handle.keep.Store(!client.Remove)

	return handle.attach(lifeEnd), nil
}

// attach returns the main process, which starts with [Attached.Follow].
func (g *guest) attach(life *os.File) *Attached {
	proc := g.newTask()
	proc.target.Container = new(mainName)

	return &Attached{task: proc, started: make(chan struct{}), life: life}
}

// Follow starts the main process, once, and copies everything it prints. It doesn't
// wait for that. A stream that ends early means that the workload has ended.
func (a *Attached) Follow(ctx context.Context, out, stderr io.Writer) {
	go func() {
		defer close(a.started)

		var params guestv1.AttachParams

		params.TaskId, params.Tunnel = mainName, *control.TunnelIDs()

		err := a.open(ctx, "attach", params, out, stderr)
		if err != nil { // Otherwise, the copy of the output sets both.
			a.err = err
			close(a.done)
		}
	}()
}

// Signal gives a main process that still starts a moment for that.
func (a *Attached) Signal(sig workload.Signal) error {
	select {
	case <-a.started:
	case <-time.After(answerLimit):
	}

	return a.task.Signal(sig)
}

// Remove stops the workload and deletes its folder.
func (a *Attached) Remove(ctx context.Context) error { return a.g.Kill(ctx) }
