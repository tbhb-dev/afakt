// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package terminal waits for input at a terminal, and sets up its lines, on Linux.
package terminal

import (
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	"golang.org/x/sys/unix"
)

// Child status codes from <asm-generic/siginfo.h>; x/sys/unix doesn't export them.
const (
	cldExited  = 1
	cldKilled  = 2
	cldDumped  = 3
	cldStopped = 5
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

// Poll waits for input at terminal for a limited time and reads once, like [Read],
// but also with a descriptor that's too high for select. An error is the system's own.
func Poll(terminal int, wait time.Duration, buf []byte) (int, error) {
	//nolint:gosec // Linux itself keeps a descriptor in 32 bits.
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

// KeepLines makes a line feed return to the left edge again, which raw mode turns off.
// So a program can write its lines as usual while the terminal hides what someone types.
func KeepLines(terminal int) error {
	state, err := unix.IoctlGetTermios(terminal, unix.TCGETS)
	if err == nil {
		state.Oflag |= unix.OPOST
		err = unix.IoctlSetTermios(terminal, unix.TCSETS, state)
	}

	return errors.Join(err)
}

// ChildSignal returns the signal delivered when a child process stops or exits.
func ChildSignal() os.Signal { return unix.SIGCHLD }

// ResizeSignal returns the signal that follows a change of the window's size.
func ResizeSignal() os.Signal { return unix.SIGWINCH }

// CheckChild checks child without collecting an exit. It sends SIGCONT only to a
// confirmed stopped child, and returns ended=true once the child has finished.
func CheckChild(child *os.Process) (bool, error) {
	if child == nil || child.Pid <= 0 {
		return false, fmt.Errorf("check child: %w", unix.EINVAL)
	}

	var info unix.Siginfo

	var err error

	for {
		err = unix.Waitid(
			unix.P_PID, child.Pid, &info,
			unix.WSTOPPED|unix.WEXITED|unix.WNOWAIT|unix.WNOHANG, nil,
		)
		if !errors.Is(err, unix.EINTR) {
			break
		}
	}

	if err != nil {
		return false, fmt.Errorf("waitid child %d: %w", child.Pid, err)
	}

	if info.Signo == 0 {
		return false, nil
	}

	switch info.Code {
	case cldExited, cldKilled, cldDumped:
		return true, nil
	case cldStopped:
		return continueChild(child)
	}

	return false, nil
}

func continueChild(child *os.Process) (bool, error) {
	err := child.Signal(unix.SIGCONT)
	if errors.Is(err, os.ErrProcessDone) {
		return true, nil
	}

	if err != nil {
		return false, fmt.Errorf("continue child %d: %w", child.Pid, err)
	}

	return false, nil
}
