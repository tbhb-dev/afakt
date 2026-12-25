// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package terminal waits for input at a terminal, and sets up its lines, on macOS.
package terminal

import (
	"errors"
	"fmt"
	"io"
	"time"

	"golang.org/x/sys/unix"
)

// Tells the errortype analyzer that unix.Errno is compared by value.
var _ error = unix.Errno(0)

// Check returns an error if [Read] can't wait for terminal. Its descriptor can be
// too high for select.
func Check(terminal int) error {
	if terminal < 0 || terminal >= unix.FD_SETSIZE {
		return fmt.Errorf("wait for file descriptor %d: %w", terminal, unix.EINVAL)
	}

	return nil
}

// Read waits for input at terminal for a limited time and reads once. It returns 0
// bytes when none came or a signal arrived, and [io.EOF] at the end of the input.
// Call [Check] first.
//
// It uses select, because kqueue doesn't work on /dev/tty on macOS.
func Read(terminal int, wait time.Duration, buf []byte) (int, error) {
	var ready unix.FdSet

	ready.Set(terminal)

	timeout := unix.NsecToTimeval(wait.Nanoseconds())

	count, err := unix.Select(terminal+1, &ready, nil, nil, &timeout)
	if err == nil && count > 0 {
		count, err = unix.Read(terminal, buf)
		if err == nil && count == 0 {
			return 0, io.EOF
		}
	}

	if errors.Is(err, unix.EINTR) {
		return 0, nil
	}

	if err != nil {
		return 0, fmt.Errorf("read terminal: %w", err)
	}

	return count, nil
}

// KeepLines makes a line feed return to the left edge again, which raw mode turns off.
// So a program can write its lines as usual while the terminal hides what someone types.
func KeepLines(terminal int) error {
	state, err := unix.IoctlGetTermios(terminal, unix.TIOCGETA)
	if err == nil {
		state.Oflag |= unix.OPOST
		err = unix.IoctlSetTermios(terminal, unix.TIOCSETA, state)
	}

	return errors.Join(err)
}
