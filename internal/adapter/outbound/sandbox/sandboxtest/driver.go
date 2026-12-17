// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package sandboxtest provides a driver contract and test-only guests.
package sandboxtest

import (
	"context"
	"fmt"
	"io"
	"net"
	"sync"

	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/sandbox"
)

const eventBuffer = 2

// Driver simulates a single guest. Tests inject port observations through Events.
type Driver struct {
	Events chan sandbox.PortEvent
	start  func(context.Context, sandbox.Command, io.Writer, io.Writer) (*process, error)
}

// NewFake echoes stdin and returns the configured exit code without running commands.
func NewFake(code int) *Driver {
	return &Driver{
		Events: make(chan sandbox.PortEvent, eventBuffer),
		start: func(ctx context.Context, _ sandbox.Command, out, _ io.Writer) (*process, error) {
			reader, writer := io.Pipe()
			proc := &process{
				exit:   sandbox.Exit{Code: 0},
				err:    nil,
				input:  writer,
				done:   make(chan struct{}),
				signal: func(_ sandbox.Signal) error { return reader.Close() },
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
	signal func(sandbox.Signal) error
	exit   sandbox.Exit
	err    error
}

func (proc *process) Stdin() io.WriteCloser         { return proc.input }
func (proc *process) Signal(s sandbox.Signal) error { return proc.signal(s) }
func (proc *process) Wait() (sandbox.Exit, error) {
	<-proc.done

	return proc.exit, proc.err
}

type guest struct {
	*Driver

	done chan struct{}

	mu      sync.Mutex
	workers sync.WaitGroup
}

// Launch creates a guest whose lifetime is independent of the launch call.
//
//nolint:ireturn // SandboxDriver returns the guest port.
func (d *Driver) Launch(ctx context.Context, _ sandbox.SandboxSpec) (port.Guest, error) {
	err := ctx.Err()
	if err != nil {
		return nil, fmt.Errorf("launch: %w", err)
	}

	return &guest{
		Driver:  d,
		done:    make(chan struct{}),
		mu:      sync.Mutex{},
		workers: sync.WaitGroup{},
	}, nil
}

func (g *guest) Health(ctx context.Context) error {
	select {
	case <-g.done:
		return sandbox.ErrStopped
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
	command sandbox.Command,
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
	command sandbox.Command,
	stdin io.Reader,
	out, stderr io.Writer,
) (sandbox.Exit, error) {
	proc, err := g.Start(ctx, command, out, stderr)
	if err != nil {
		return sandbox.Exit{}, err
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

func (g *guest) WatchPorts(ctx context.Context) (<-chan sandbox.PortEvent, error) {
	g.mu.Lock()
	defer g.mu.Unlock()

	err := g.Health(ctx)
	if err != nil {
		return nil, err
	}

	events := make(chan sandbox.PortEvent)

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

func (*guest) Dial(context.Context, uint16) (net.Conn, error) { return nil, sandbox.ErrUnsupported }

func (*guest) ExtractGit(context.Context, string, io.Writer) error { return sandbox.ErrUnsupported }

func (*guest) ExtractArchive(
	context.Context,
	int64,
	io.Writer,
) error {
	return sandbox.ErrUnsupported
}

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
