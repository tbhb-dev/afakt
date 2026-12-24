// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build darwin || linux

package cliprompt

import (
	"errors"
	"fmt"
	"io"
	"time"

	"golang.org/x/sys/unix"
)

// Tells the errortype analyzer that unix.Errno is compared by value.
var _ error = unix.Errno(0)

// usable reports whether readFor can wait for fd.
func usable(fd int) bool { return 0 <= fd && fd < unix.FD_SETSIZE }

// readFor waits for input at terminal for a limited time and reads once. It returns 0
// bytes when none came or a signal arrived, and [io.EOF] at the end of the input.
// It uses select, because kqueue doesn't work on /dev/tty on macOS.
func readFor(terminal int, wait time.Duration, buf []byte) (int, error) {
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
