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

	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/guest/rpc"
)

const followDelay = time.Second

// Attached is a new workload whose main process this command waits for. It is
// that process's [port.Process] once [Attached.Follow] has been called.
type Attached struct {
	*guestProcess

	life *os.File // The supervisor reads the other end, which ends when we exit.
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

	proc := new(guestProcess)
	proc.g, proc.done = handle, make(chan struct{})

	return &Attached{guestProcess: proc, life: lifeEnd}, nil
}

// Follow copies everything the main process prints, from its start, out of the
// guest's log of it. A call has a time limit, so the next one goes on from where
// the last one ended. A call that fails is made again for as long as the
// supervisor runs, because the workload runs as long.
func (a *Attached) Follow(ctx context.Context, out, stderr io.Writer) {
	go func() {
		defer close(a.done)

		var req rpc.Request

		for {
			conn, err := a.g.call(ctx, "RunContainer", req)
			if err == nil {
				a.exit, a.err = readOutput(conn.Conn, out, stderr, &req.Offset)
				_ = conn.Close()

				if !errors.Is(a.err, errCut) {
					return
				}
			} else if a.g.exited(0) || ctx.Err() != nil {
				a.err = a.g.explain(ctx, err)

				return
			}

			time.Sleep(followDelay)
		}
	}()
}

// Remove stops the workload and deletes its folder.
func (a *Attached) Remove(ctx context.Context) error { return a.g.Kill(ctx) }
