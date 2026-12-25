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
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"golang.org/x/term"

	"go.tbhb.dev/afakt/internal/driver/terminal/host"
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

	startErr := cmd.Start()
	if startErr != nil {
		return 0, fmt.Errorf("run terminal program: %w", startErr)
	}

	var observeErr error

	if childSig := host.ChildSignal(); childSig != nil {
		signals := make(chan os.Signal, 1)
		signal.Notify(signals, childSig)

		observeErr = observeChild(ctx, cmd.Process, signals, host.CheckChild)
		signal.Stop(signals)
	}

	return runResult(ctx, observeErr, cmd.Wait())
}

func observeChild(
	ctx context.Context,
	child *os.Process,
	signals <-chan os.Signal,
	check func(*os.Process) (bool, error),
) error {
	for {
		if ctx.Err() != nil {
			return nil //nolint:nilerr // Stop observing on cancellation; cmd.Wait reports the cause.
		}

		ended, err := check(child)
		if ended || err != nil {
			return err
		}

		select {
		case <-ctx.Done():
			return nil
		case <-signals:
		}
	}
}

func runResult(ctx context.Context, observeErr, waitErr error) (int, error) {
	if observeErr != nil {
		observeErr = fmt.Errorf("observe terminal program: %w", observeErr)
	}

	cause := context.Cause(ctx)
	if cause != nil {
		return 0, errors.Join(cause, observeErr)
	}

	if child, ok := errors.AsType[*exec.ExitError](waitErr); ok {
		return exitStatus(child.ProcessState), observeErr
	}

	if waitErr != nil {
		return 0, errors.Join(observeErr, fmt.Errorf("run terminal program: %w", waitErr))
	}

	return 0, observeErr
}

func exitStatus(state *os.ProcessState) int {
	if status, ok := state.Sys().(syscall.WaitStatus); ok && status.Signal() == syscall.SIGINT {
		return interruptStatus
	}

	return state.ExitCode()
}
