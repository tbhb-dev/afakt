// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package host picks the terminal driver of the system that runs the program.
package host

import (
	"errors"
	"os"
	"time"

	"go.tbhb.dev/afakt/internal/driver/macos/terminal"
)

// Check returns an error if [Read] can't wait for fd.
func Check(fd int) error {
	return terminal.Check(fd) //nolint:wrapcheck // It names the descriptor.
}

// Read waits for input at fd for a limited time and reads once. It returns 0 bytes
// when none came or a signal arrived, and [io.EOF] at the end of the input.
func Read(fd int, wait time.Duration, buf []byte) (int, error) {
	return terminal.Read(fd, wait, buf) //nolint:wrapcheck // It says what failed.
}

// Poll does the same as [Read] without a limit on fd, and needs no [Check]. Its error
// is the system's own.
func Poll(fd int, wait time.Duration, buf []byte) (int, error) {
	count, err := terminal.Poll(fd, wait, buf)

	return count, errors.Join(err)
}

// KeepLines makes a line feed return to the left edge again after raw mode.
func KeepLines(fd int) error {
	return terminal.KeepLines(fd) //nolint:wrapcheck // The caller says what it's for.
}

// ChildSignal returns the signal for a child stop or exit, or nil when unsupported.
func ChildSignal() os.Signal { return terminal.ChildSignal() }

// ResizeSignal returns the signal that follows a change of the window's size, or nil
// when unsupported.
func ResizeSignal() os.Signal { return terminal.ResizeSignal() }

// CheckChild checks child without collecting an exit and continues it if stopped.
func CheckChild(child *os.Process) (bool, error) {
	return terminal.CheckChild(child) //nolint:wrapcheck // Driver gives context.
}
