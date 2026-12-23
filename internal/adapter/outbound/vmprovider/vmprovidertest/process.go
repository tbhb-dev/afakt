// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovidertest

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"

	"go.tbhb.dev/afakt/internal/domain/workload"
	hostprocess "go.tbhb.dev/afakt/internal/support/process"
)

var _ error = (*exec.ExitError)(nil)

// NewProcessVMProvider runs trusted test commands directly on the host without isolation.
func NewProcessVMProvider() *VMProvider {
	return &VMProvider{Events: make(chan workload.PortEvent, eventBuffer), start: startHost}
}

func startHost(
	ctx context.Context,
	command workload.Command,
	out, stderr io.Writer,
) (*process, error) {
	if len(command.Args) == 0 {
		return nil, workload.ErrUnsupported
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
		exit:  workload.Exit{Code: 0},
		err:   nil,
		input: input,
		done:  make(chan struct{}),
		signal: func(s workload.Signal) error {
			switch s {
			case workload.Kill:
				return cmd.Process.Kill()
			case workload.Terminate:
				return hostprocess.Terminate(cmd.Process)
			case workload.Interrupt:
				return cmd.Process.Signal(os.Interrupt)
			case "CONT":
				return hostprocess.Resume(cmd.Process)
			default:
				return workload.ErrUnsupported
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
