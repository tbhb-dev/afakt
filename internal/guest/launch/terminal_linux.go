// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package launch

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"golang.org/x/sys/unix"
)

// signalBase is what a shell adds to a signal's number for an exit code.
const signalBase = 128

// parent runs the request in a child, which becomes the command with the
// terminal in the foreground. It returns the exit code for the launcher once
// the command has ended.
//
//coverage:ignore The TestTerminal tests run the launcher in a child process.
func parent(request Request) (int, error) {
	// A channel for each signal, so that many of one can't crowd out another.
	arrived := make(map[os.Signal]chan os.Signal)

	for _, passed := range []os.Signal{unix.SIGHUP, unix.SIGINT, unix.SIGTERM, unix.SIGWINCH} {
		arrived[passed] = make(chan os.Signal, 1)
		signal.Notify(arrived[passed], passed)
	}

	request.Terminal = false

	argument, err := json.Marshal(request)
	if err != nil {
		return exitFailed, fmt.Errorf("pass on the request: %w", err)
	}

	sys := new(syscall.SysProcAttr)
	// The child has a group of its own, in the foreground of the terminal on
	// input. Without a terminal there, the start fails.
	sys.Setpgid, sys.Foreground, sys.Ctty = true, true, unix.Stdin

	attr := new(syscall.ProcAttr)
	attr.Env, attr.Files, attr.Sys = os.Environ(), []uintptr{0, 1, 2}, sys

	//nolint:gosec // The launcher itself, with the request that it got.
	command, err := syscall.ForkExec("/proc/self/exe", []string{os.Args[0], string(argument)}, attr)
	if err != nil {
		return exitFailed, fmt.Errorf("start the command on the terminal: %w", err)
	}

	// Without this, handing over the terminal from the background would stop the
	// launcher. A child inherits an ignored signal, so it comes after the start.
	signal.Ignore(unix.SIGTTOU)

	for _, signals := range arrived {
		go func() {
			for received := range signals {
				number, _ := received.(syscall.Signal)
				_ = unix.Kill(-command, number) // The command may have ended.
			}
		}()
	}

	return wait(command)
}

// wait continues the command whenever it stops, because no shell is there to
// do it, and returns its exit code. As process 1, the launcher also collects
// the processes whose parent has ended.
//
//coverage:ignore The TestTerminal tests run the launcher in a child process.
func wait(command int) (int, error) {
	for {
		var status unix.WaitStatus

		pid, err := unix.Wait4(-1, &status, unix.WUNTRACED, nil)

		switch {
		case errors.Is(err, unix.EINTR):
		case err != nil:
			return exitFailed, fmt.Errorf("wait for the command: %w", err)
		case pid != command:
		case status.Stopped():
			// This fails if the terminal is gone. The command hears of that by HUP.
			_ = unix.IoctlSetPointerInt(unix.Stdin, unix.TIOCSPGRP, command)
			_ = unix.Kill(-command, unix.SIGCONT)
		case status.Signaled():
			return signalBase + int(status.Signal()), nil
		default:
			return status.ExitStatus(), nil
		}
	}
}
