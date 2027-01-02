// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build unix

package terminal

import (
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	"golang.org/x/sys/unix"
)

// Tells the errortype analyzer that unix.Errno is compared by value.
var _ error = unix.Errno(0)

// The controlling terminal reads and writes.
func open() (*os.File, *os.File, error) {
	terminal, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		return nil, nil, fmt.Errorf("open the terminal: %w", err)
	}

	return terminal, terminal, nil
}

func check(terminal int) error {
	if terminal < 0 || terminal >= unix.FD_SETSIZE {
		return fmt.Errorf("wait for file descriptor %d: %w", terminal, unix.EINVAL)
	}

	return nil
}

// It uses select, because kqueue doesn't work on /dev/tty on macOS.
func read(terminal int, wait time.Duration, buf []byte) (int, error) {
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

func keepLines(terminal int) error {
	state, err := unix.IoctlGetTermios(terminal, getLines)
	if err == nil {
		state.Oflag |= unix.OPOST
		err = unix.IoctlSetTermios(terminal, setLines, state)
	}

	return errors.Join(err)
}

func obeyEscapes(int) (func() error, error) { return func() error { return nil }, nil }

func childSignal() os.Signal { return unix.SIGCHLD }

func resizeSignal() os.Signal { return unix.SIGWINCH }
