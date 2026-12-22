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

	// The supervisor reads the other ends, and life closes when we exit.
	input, life *os.File
}

// Run launches a workload for a command that waits for its main process.
func (p Provider) Run(
	ctx context.Context, spec workload.WorkloadSpec, client Client,
) (*Attached, error) {
	input, inputEnd, err := os.Pipe()
	if err != nil {
		return nil, errors.Join(err)
	}

	life, lifeEnd, err := os.Pipe()
	if err != nil {
		return nil, errors.Join(err, input.Close(), inputEnd.Close())
	}
	// Only the supervisor may hold these, so a write fails once it's gone.
	defer func() { _ = input.Close(); _ = life.Close() }()

	handle := new(guest)
	handle.client, handle.pipes = &client, []*os.File{input, life}

	err = p.launch(ctx, handle, spec)
	if err != nil {
		return nil, errors.Join(err, inputEnd.Close(), lifeEnd.Close())
	}

	// A lost workload keeps its disks, unless the caller wants none of them.
	handle.keep.Store(!client.Remove)

	proc := new(process)
	proc.g, proc.done = handle, make(chan struct{})

	return &Attached{process: proc, input: inputEnd, life: lifeEnd}, nil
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

// Stdin is the main process's input, which the supervisor passes on.
func (a *Attached) Stdin() io.WriteCloser { return pipeInput{a.input} }

type pipeInput struct{ pipe *os.File }

func (i pipeInput) Write(data []byte) (int, error) { return sendInput(i.pipe, data) }

// Close ends the input. The pipe stays open for the supervisor to watch.
func (i pipeInput) Close() error {
	return errors.Join(rpc.Send(i.pipe, rpc.Frame{Offset: 0, Kind: "eof", Data: nil}))
}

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
