// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package terminaltool hands an interactive terminal to a child process.
package terminaltool

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"

	"golang.org/x/term"

	"go.tbhb.dev/afakt/internal/support/process"
)

var _ error = (*exec.ExitError)(nil) // errors.AsType matches the pointer.

const (
	terminationGrace = 5 * time.Second
	interruptStatus  = 130
)

// Run starts the program at an absolute path with terminal as stdin and out
// as both stdout and stderr. A nonzero exit status is a result, and SIGINT
// maps to 130. Run restores the terminal state before returning.
func Run(
	ctx context.Context,
	terminal, out *os.File,
	path string,
	args ...string,
) (_ int, err error) {
	if !filepath.IsAbs(path) {
		return 0, fmt.Errorf("terminal program path must be absolute: %w", os.ErrInvalid)
	}

	terminalFD := int(terminal.Fd())

	state, err := term.GetState(terminalFD)
	if err != nil {
		return 0, fmt.Errorf("save terminal state: %w", err)
	}

	defer func() {
		restoreErr := term.Restore(terminalFD, state)
		if restoreErr != nil {
			err = errors.Join(err, fmt.Errorf("restore terminal state: %w", restoreErr))
		}
	}()

	//nolint:gosec // The caller supplies a verified absolute program path.
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.Stdin = terminal
	cmd.Stdout = out
	cmd.Stderr = out
	cmd.Cancel = func() error { return process.Terminate(cmd.Process) }
	cmd.WaitDelay = terminationGrace

	runErr := cmd.Run()

	cause := context.Cause(ctx)
	if cause != nil {
		return 0, cause //nolint:wrapcheck // Return the caller's cancellation cause unchanged.
	}

	if child, ok := errors.AsType[*exec.ExitError](runErr); ok {
		return exitStatus(child.ProcessState), nil
	}

	if runErr != nil {
		return 0, fmt.Errorf("run terminal program: %w", runErr)
	}

	return 0, nil
}

func exitStatus(state *os.ProcessState) int {
	if status, ok := state.Sys().(syscall.WaitStatus); ok && status.Signal() == syscall.SIGINT {
		return interruptStatus
	}

	return state.ExitCode()
}
