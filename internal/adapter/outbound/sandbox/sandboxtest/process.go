// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package sandboxtest

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"syscall"

	"go.tbhb.dev/afakt/internal/domain/sandbox"
)

var _ error = (*exec.ExitError)(nil)

// NewProcessDriver runs trusted test commands directly on the host without isolation.
func NewProcessDriver() *Driver {
	return &Driver{Events: make(chan sandbox.PortEvent, eventBuffer), start: startHost}
}

func startHost(
	ctx context.Context,
	command sandbox.Command,
	out, stderr io.Writer,
) (*process, error) {
	if len(command.Args) == 0 {
		return nil, sandbox.ErrUnsupported
	}
	//nolint:gosec // Only test fixtures supply host commands.
	cmd := exec.CommandContext(ctx, command.Args[0], command.Args[1:]...)
	cmd.Dir = command.Dir
	cmd.Env = append(cmd.Environ(), command.Env...)
	cmd.Stdout = out
	cmd.Stderr = stderr

	input, err := cmd.StdinPipe()
	if err != nil {
		return nil, fmt.Errorf("stdin pipe: %w", err)
	}

	err = cmd.Start()
	if err != nil {
		return nil, fmt.Errorf("start: %w", err)
	}

	proc := &process{
		exit:  sandbox.Exit{Code: 0},
		err:   nil,
		input: input,
		done:  make(chan struct{}),
		signal: func(s sandbox.Signal) error {
			switch s {
			case sandbox.Kill:
				return cmd.Process.Kill()
			case sandbox.Terminate:
				return cmd.Process.Signal(syscall.SIGTERM)
			case sandbox.Interrupt:
				return cmd.Process.Signal(os.Interrupt)
			default:
				return sandbox.ErrUnsupported
			}
		},
	}
	go func() {
		defer close(proc.done)

		err := cmd.Wait()

		proc.exit.Code = cmd.ProcessState.ExitCode()

		_, exited := errors.AsType[*exec.ExitError](err)
		if !exited {
			proc.err = err
		}
	}()

	return proc, nil
}
