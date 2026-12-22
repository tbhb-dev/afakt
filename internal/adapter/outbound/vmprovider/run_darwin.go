// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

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
	*process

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

	handle := new(guest)
	handle.client, handle.pipes = &client, []*os.File{life}

	err = p.launch(ctx, handle, spec)
	if err != nil {
		return nil, errors.Join(err, lifeEnd.Close())
	}

	// A lost workload keeps its disks, unless the caller wants none of them.
	handle.keep.Store(!client.Remove)

	proc := new(process)
	proc.g, proc.done = handle, make(chan struct{})

	return &Attached{process: proc, life: lifeEnd}, nil
}

// Follow copies everything the main process prints, from its start.
func (a *Attached) Follow(ctx context.Context, out, stderr io.Writer) {
	go func() {
		defer close(a.done)

		a.exit.Code, a.err = a.g.replay(ctx, out, stderr)
	}()
}

// Remove stops the workload and deletes its folder.
func (a *Attached) Remove(ctx context.Context) error { return a.g.Kill(ctx) }

// replay reads the guest's log of the main process. A call has a time limit, so
// the next one goes on from where the last one ended.
func (g *guest) replay(ctx context.Context, out, stderr io.Writer) (int, error) {
	var req rpc.Request

	for {
		conn, err := g.call(ctx, "RunContainer", req)
		if err != nil {
			return 0, errors.Join(err)
		}

		exit, err := readOutput(conn.Conn, out, stderr, &req.Offset)
		_ = conn.Close()

		if !errors.Is(err, errCut) {
			return exit.Code, errors.Join(err)
		}

		time.Sleep(followDelay)
	}
}
