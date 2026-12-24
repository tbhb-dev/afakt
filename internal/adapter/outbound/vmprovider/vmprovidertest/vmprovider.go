// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package vmprovidertest provides a provider contract and test-only guests.
package vmprovidertest

import (
	"context"
	"fmt"
	"io"
	"net"
	"sync"

	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

const eventBuffer = 2

// VMProvider simulates a guest per workload. Tests inject port observations through Events.
type VMProvider struct {
	Events chan workload.PortEvent
	mu     sync.Mutex        //exhaustruct:optional
	guests map[string]*guest //exhaustruct:optional
	start  func(context.Context, workload.Command, io.Writer, io.Writer) (*process, error)
}

// NewFake echoes stdin and returns the configured exit code without running commands.
func NewFake(code int) *VMProvider {
	return &VMProvider{
		Events: make(chan workload.PortEvent, eventBuffer),
		start: func(ctx context.Context, _ workload.Command, out, _ io.Writer) (*process, error) {
			reader, writer := io.Pipe()
			proc := &process{
				exit:   workload.Exit{Code: 0},
				err:    nil,
				input:  writer,
				done:   make(chan struct{}),
				signal: func(_ workload.Signal) error { return reader.Close() },
			}
			stop := context.AfterFunc(ctx, func() { _ = reader.Close() })

			go func() {
				defer close(proc.done)
				defer stop()

				_, err := io.Copy(out, reader)
				_ = reader.Close()

				proc.exit.Code = code
				if err != nil {
					proc.exit.Code = -1
				}
			}()

			return proc, nil
		},
	}
}

type process struct {
	input  io.WriteCloser
	done   chan struct{}
	signal func(workload.Signal) error
	exit   workload.Exit
	err    error
}

func (proc *process) Stdin() io.WriteCloser          { return proc.input }
func (proc *process) Signal(s workload.Signal) error { return proc.signal(s) }
func (proc *process) Wait() (workload.Exit, error) {
	<-proc.done

	return proc.exit, proc.err
}

type guest struct {
	*VMProvider

	done chan struct{}

	mu      sync.Mutex
	workers sync.WaitGroup
}

// Launch creates a guest whose lifetime is independent of the launch call. As the
// local provider does, it adopts the live guest of a labelled workload.
//
//nolint:ireturn // VMProvider returns the guest port.
func (d *VMProvider) Launch(ctx context.Context, spec workload.WorkloadSpec) (port.Guest, error) {
	err := ctx.Err()
	if err != nil {
		return nil, fmt.Errorf("launch: %w", err)
	}

	d.mu.Lock()
	defer d.mu.Unlock()

	workloadID := spec.Labels["afakt.workload"]
	if old := d.guests[workloadID]; old != nil && old.Health(ctx) == nil {
		return old, nil
	}

	created := &guest{
		VMProvider: d,
		done:       make(chan struct{}),
		mu:         sync.Mutex{},
		workers:    sync.WaitGroup{},
	}
	if workloadID != "" {
		if d.guests == nil {
			d.guests = map[string]*guest{}
		}

		d.guests[workloadID] = created
	}

	return created, nil
}

// Discard kills the guest of a labelled workload, if it has one.
func (d *VMProvider) Discard(ctx context.Context, spec workload.WorkloadSpec) error {
	d.mu.Lock()
	defer d.mu.Unlock()

	if old := d.guests[spec.Labels["afakt.workload"]]; old != nil {
		return old.Kill(ctx)
	}

	return nil
}

func (g *guest) Health(ctx context.Context) error {
	select {
	case <-g.done:
		return workload.ErrStopped
	default:
	}

	err := ctx.Err()
	if err != nil {
		return fmt.Errorf("health: %w", err)
	}

	return nil
}

//nolint:ireturn // Guest.Start returns the process port.
func (g *guest) Start(
	ctx context.Context,
	command workload.Command,
	out, stderr io.Writer,
) (port.Process, error) {
	g.mu.Lock()
	defer g.mu.Unlock()

	err := g.Health(ctx)
	if err != nil {
		return nil, err
	}

	child, cancel := context.WithCancel(ctx)

	proc, err := g.start(child, command, out, stderr)
	if err != nil {
		cancel()

		return nil, err
	}

	g.workers.Go(func() {
		defer cancel()

		select {
		case <-g.done:
			cancel()
			<-proc.done
		case <-proc.done:
		}
	})

	return proc, nil
}

func (g *guest) Exec(
	ctx context.Context,
	command workload.Command,
	stdin io.Reader,
	out, stderr io.Writer,
) (workload.Exit, error) {
	proc, err := g.Start(ctx, command, out, stderr)
	if err != nil {
		return workload.Exit{}, err
	}

	if stdin != nil {
		_, err = io.Copy(proc.Stdin(), stdin)
	}

	_ = proc.Stdin().Close()

	result, waitErr := proc.Wait()
	if err != nil {
		return result, fmt.Errorf("stdin: %w", err)
	}

	if waitErr != nil {
		return result, fmt.Errorf("wait: %w", waitErr)
	}

	return result, nil
}

func (g *guest) WatchPorts(ctx context.Context) (<-chan workload.PortEvent, error) {
	g.mu.Lock()
	defer g.mu.Unlock()

	err := g.Health(ctx)
	if err != nil {
		return nil, err
	}

	events := make(chan workload.PortEvent)

	g.workers.Go(func() {
		defer close(events)

		for {
			select {
			case <-ctx.Done():
				return
			case <-g.done:
				return
			case event, ok := <-g.Events:
				if !ok {
					return
				}

				select {
				case events <- event:
				case <-ctx.Done():
					return
				case <-g.done:
					return
				}
			}
		}
	})

	return events, nil
}

func (*guest) Dial(
	context.Context,
	uint16,
) (net.Conn, error) {
	return nil, workload.ErrUnsupported
}

func (*guest) ExtractGit(
	context.Context,
	string,
	io.Writer,
) error {
	return workload.ErrUnsupported
}

func (*guest) ExtractArchive(
	context.Context,
	int64,
	io.Writer,
) error {
	return workload.ErrUnsupported
}

func (*guest) WorkDisk() string                     { return "" }
func (g *guest) Shutdown(ctx context.Context) error { return g.Kill(ctx) }
func (g *guest) Kill(context.Context) error {
	g.mu.Lock()
	defer g.mu.Unlock()

	select {
	case <-g.done:
		return nil
	default:
		close(g.done)
	}

	g.workers.Wait()

	return nil
}
