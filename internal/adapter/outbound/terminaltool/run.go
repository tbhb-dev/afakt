// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package terminaltool hands an interactive terminal to a child process.
package terminaltool

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"golang.org/x/term"

	processhost "go.tbhb.dev/afakt/internal/driver/process/host"
	terminaldriver "go.tbhb.dev/afakt/internal/driver/terminal"
)

var _ error = (*exec.ExitError)(nil) // errors.AsType matches the pointer.

const (
	terminationGrace = 5 * time.Second
	interruptStatus  = 130
	// Pop a Kitty keyboard mode, reset xterm's modified keys and show the cursor.
	restoreDisplaySeq = "\x1b[<u\x1b[>4m\x1b[?25h"
)

// Run starts the program at an absolute path with terminal as stdin and out
// as both stdout and stderr. A nonzero exit status is a result, and SIGINT
// maps to 130. Run restores the basic terminal state before returning. After a
// signal ends the program, it also attempts display recovery on the same tty.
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

	//nolint:gosec // The caller supplies a verified absolute program path.
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.Stdin = terminal
	cmd.Stdout = out
	cmd.Stderr = out
	cmd.Cancel = func() error { return processhost.Terminate(ctx, cmd.Process) }
	cmd.WaitDelay = terminationGrace

	defer func() {
		restoreErr := term.Restore(terminalFD, state)
		if restoreErr != nil {
			err = errors.Join(err, fmt.Errorf("restore terminal state: %w", restoreErr))
		}

		if endedBySignal(cmd.ProcessState) {
			displayErr := restoreDisplay(terminal, out)
			if displayErr != nil {
				err = errors.Join(err, displayErr)
			}
		}
	}()

	startErr := cmd.Start()
	if startErr != nil {
		return 0, fmt.Errorf("run terminal program: %w", startErr)
	}

	var observeErr error

	if childSig := terminaldriver.ChildSignal(); childSig != nil {
		signals := make(chan os.Signal, 1)
		signal.Notify(signals, childSig)

		observeErr = observeChild(ctx, cmd.Process, signals, terminaldriver.CheckChild)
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

func endedBySignal(state *os.ProcessState) bool {
	if state == nil {
		return false
	}

	status, ok := state.Sys().(syscall.WaitStatus)

	return ok && status.Signaled()
}

func restoreDisplay(terminal, out *os.File) error {
	if !sameTerminal(terminal, out) {
		return nil
	}

	_, err := io.WriteString(out, restoreDisplaySeq)
	if err != nil {
		return fmt.Errorf("restore terminal display: %w", err)
	}

	return nil
}

func sameTerminal(terminal, out *os.File) bool {
	if terminal == nil || out == nil ||
		!term.IsTerminal(int(terminal.Fd())) || !term.IsTerminal(int(out.Fd())) {
		return false
	}

	inputInfo, inputErr := terminal.Stat()
	outputInfo, outputErr := out.Stat()

	return inputErr == nil && outputErr == nil && os.SameFile(inputInfo, outputInfo)
}

func exitStatus(state *os.ProcessState) int {
	if status, ok := state.Sys().(syscall.WaitStatus); ok && status.Signal() == syscall.SIGINT {
		return interruptStatus
	}

	return state.ExitCode()
}
