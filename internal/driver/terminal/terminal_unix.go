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

func poll(terminal int, wait time.Duration, buf []byte) (int, error) {
	//nolint:gosec // The system itself keeps a descriptor in 32 bits.
	fds := []unix.PollFd{{Fd: int32(terminal), Events: unix.POLLIN, Revents: 0}}

	ready, err := unix.Poll(fds, int(wait.Milliseconds()))
	if err == nil && ready > 0 {
		ready, err = unix.Read(terminal, buf)
		if err == nil && ready == 0 {
			return 0, io.EOF
		}
	}

	if errors.Is(err, unix.EINTR) {
		return 0, nil
	}

	if err != nil {
		return 0, errors.Join(err)
	}

	return ready, nil
}

func keepLines(terminal int) error {
	state, err := unix.IoctlGetTermios(terminal, getLines)
	if err == nil {
		state.Oflag |= unix.OPOST
		err = unix.IoctlSetTermios(terminal, setLines, state)
	}

	return errors.Join(err)
}

func childSignal() os.Signal { return unix.SIGCHLD }

func resizeSignal() os.Signal { return unix.SIGWINCH }
