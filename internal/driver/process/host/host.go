// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package host picks the process driver of the system that a program is built for.
package host

import (
	"context"
	"errors"
	"os"
	"os/exec"

	"go.tbhb.dev/afakt/internal/driver/process"
)

var _ process.System = system{}

// Identity tells a process apart from a later one with the same ID. The error wraps
// [process.ErrGone] if no process with the ID is running. It works after its context
// has ended too, because a caller often needs it then.
func Identity(_ context.Context, pid int) (string, error) {
	identity, err := process.Identity(pid, system{}.Identity)

	return identity, errors.Join(err)
}

// Paused reports whether a signal or a debugger has stopped the process. On Windows,
// none counts as stopped.
func Paused(ctx context.Context, pid int) bool { return system{}.Paused(ctx, pid) }

// Terminate asks a process to end. On macOS and Linux, it sends SIGTERM, which the
// process may catch to clean up, or ignore. A nil error means that the signal was
// sent, so wait until Identity reports [process.ErrGone], and use Kill on the process
// if that takes too long. On Windows, it ends the process at once, without a chance
// to clean up, so ask the process through a channel of your own first if it has
// state to save. It works after its context has ended.
func Terminate(_ context.Context, target *os.Process) error {
	return errors.Join(system{}.Terminate(target))
}

// KillGroup sends SIGKILL to the process group that pid leads on macOS and Linux. It
// treats a group that's already gone as success, rejects an ID that can't lead one
// with [os.ErrInvalid], and returns [errors.ErrUnsupported] on Windows. It works after
// its context has ended.
func KillGroup(_ context.Context, pid int) error {
	return errors.Join(process.KillGroup(pid, system{}.KillGroup))
}

// Group makes a cancelled command take its children along. Call it before the start of
// a command that has a context. It does nothing on Windows.
func Group(command *exec.Cmd) { system{}.Group(command) }

// Detach makes command outlive this process and its terminal or console. Call it
// before the start.
func Detach(command *exec.Cmd) { system{}.Detach(command) }

// Groups reports whether this system can end a process with all its children.
func Groups() bool { return system{}.Groups() }

// Signed reports whether the file at path meets an Apple code requirement. Every file
// meets an empty one. Linux and Windows return [errors.ErrUnsupported].
func Signed(ctx context.Context, path, requirement string) (bool, error) {
	signed, err := system{}.Signed(ctx, path, requirement)

	return signed, errors.Join(err)
}
