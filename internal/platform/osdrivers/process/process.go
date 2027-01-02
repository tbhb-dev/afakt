// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package process checks and ends another process of the host, and says whether
// this one has an administrator's rights.
package process

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"syscall"
)

// ErrGone means that no process with the ID is running: none has it, or the one
// that does has ended and its parent hasn't collected it yet.
var ErrGone = errors.New("process is gone")

// The errortype analyzer needs this to know how syscall.Errno is used.
var _ error = syscall.Errno(0)

// ErrElevated means that this process has an administrator's rights.
var ErrElevated = errors.New("this process has an administrator's rights")

// Token is the access token of a process, as Windows has one.
type Token interface{ IsElevated() bool }

// RefuseElevated fails with [ErrElevated] if token is elevated. Nothing turns it off.
func RefuseElevated(token Token) error {
	if token.IsElevated() {
		return ErrElevated
	}

	return nil
}

// Identity tells a process apart from a later one with the same ID. The error wraps
// [ErrGone] if no process with the ID is running. It works after its context has ended
// too, because a caller often needs it then.
func Identity(_ context.Context, pid int) (string, error) {
	// No started process has such an ID. Each system reads one in its own way,
	// and none of those answers means that a process is gone.
	if pid <= 0 {
		return "", fmt.Errorf("process %d: %w", pid, os.ErrInvalid)
	}

	return identity(pid)
}

// Paused reports whether a signal or a debugger has stopped the process. On Windows,
// that's when every thread of it is suspended, apart from one that waits to tell a
// debugger of the stop.
func Paused(ctx context.Context, pid int) bool { return paused(ctx, pid) }

// Terminate asks a process to end. On macOS and Linux, it sends SIGTERM, which the
// process may catch to clean up, or ignore. A nil error means that the signal was
// sent, so wait until Identity reports [ErrGone], and use Kill on the process if that
// takes too long. On Windows, it ends the process at once, without a chance to clean
// up, so ask the process through a channel of your own first if it has state to save.
// It works after its context has ended.
func Terminate(_ context.Context, target *os.Process) error { return terminate(target) }

// Interrupt asks a process as Ctrl-C does, which a program catches to stop cleanly. On
// Windows, it sends Ctrl-Break, which Go programs get as an interrupt. There it only
// reaches a process whose command went through [Interruptible]. A nil error means that
// the signal was sent, so wait for the process to end. It works after its context has
// ended.
func Interrupt(_ context.Context, target *os.Process) error { return interrupt(target) }

// Interruptible lets [Interrupt] reach the process of command. Call it before the start.
// It does nothing on Linux and macOS. On Windows, the child leads a process group of its
// own, so that a Ctrl-C at this program's console no longer reaches it. A program
// without a console gets one.
func Interruptible(command *exec.Cmd) { interruptible(command) }

// KillGroup ends the command that pid names, and all that it started. It treats a
// command that's already gone as success, rejects an ID that can't lead a group with
// [os.ErrInvalid], and works after its context has ended.
//
// On macOS and Linux, it sends SIGKILL to the process group that pid leads. On Windows,
// it ends the job that [Start] made for the command. For a process without a job here, it
// ends only that process.
func KillGroup(_ context.Context, pid int) error {
	// Zero and minus one address special signal targets.
	if pid <= 1 || int64(pid) > math.MaxInt32 {
		return fmt.Errorf("process group %d: %w", pid, os.ErrInvalid)
	}

	return killGroup(pid)
}

// Group makes a cancelled command take along all that it started. Call it before the
// start of a command that has a context, and start the command with [Start].
//
// On Windows, what the command started also ends when this process ends. A prepared
// command starts suspended, so one that [Start] didn't start never runs. It stays in
// this process's jobs, even with [Detach].
func Group(command *exec.Cmd) { group(command) }

// Start starts command. Use it for each command that [Group] prepared. On Windows, it
// puts such a command in a job before the command can run, and fails if it can't. The job
// stays open until [KillGroup] or until this process ends.
func Start(command *exec.Cmd) error { return start(command) }

// Detach makes command outlive this process and its terminal or console. Call it
// before the start.
//
// On Windows, unless [Group] prepared the command too, it takes the child out of this
// process's job object, which may end
// its processes when it closes. A job that forbids that makes the start fail with an
// error that wraps [os.ErrPermission], so no child runs that the caller wrongly takes
// for detached. The command can't start again: to run the child attached, build another
// without Detach. In nested jobs, Windows takes the child only out of those below the
// first one that forbids it, and reports no error for the rest.
func Detach(command *exec.Cmd) { detach(command) }

// Groups reports whether this system can end a process with all its children.
func Groups() bool { return groups }
