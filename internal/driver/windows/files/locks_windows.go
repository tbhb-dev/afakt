// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package files

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows"

	"go.tbhb.dev/afakt/internal/driver/files"
)

// lock is a file that's open with a restrictive share mode.
type lock struct{ *os.File }

// TryLock takes the lock on the file at path without waiting. It returns
// [files.ErrLocked] when someone else holds it.
//
// Holding the lock means having the file open with a restrictive share mode. A
// child can inherit such a handle. It couldn't inherit a LockFileEx lock, which
// is tied to the process that took it.
//
//nolint:ireturn // Callers must not see which system's lock they have.
func (FS) TryLock(path string, mode files.Mode) (files.Lock, error) {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, fmt.Errorf("lock: %w", err)
	}

	// Always share deletion, so that a locked workload folder can be removed.
	access, share := uint32(windows.GENERIC_READ), uint32(windows.FILE_SHARE_DELETE)
	if mode == files.Shared {
		share |= windows.FILE_SHARE_READ
	} else {
		access |= windows.GENERIC_WRITE
	}

	handle, err := windows.CreateFile(name, access, share, nil,
		windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if errors.Is(err, windows.ERROR_SHARING_VIOLATION) {
		return nil, files.ErrLocked
	}

	if err != nil {
		return nil, fmt.Errorf("lock: %w", err)
	}

	return &lock{os.NewFile(uintptr(handle), path)}, nil
}

// WaitLock waits until it has the lock on the file at path, or until ctx ends.
//
//nolint:ireturn // As above.
func (f FS) WaitLock(ctx context.Context, path string, mode files.Mode) (files.Lock, error) {
	var held files.Lock

	err := files.Poll(ctx, func() error {
		var err error

		held, err = f.TryLock(path, mode)

		return err
	})

	return held, err //nolint:wrapcheck // Both functions say what they did.
}

// Unlock closes this process's handle. A child that ShareWith named keeps its own.
func (l *lock) Unlock() error {
	err := l.Close()
	if err != nil {
		return fmt.Errorf("unlock: %w", err)
	}

	return nil
}

// ShareWith passes the lock to command, which then holds it for as long as it
// runs. Call it before command starts.
func (l *lock) ShareWith(command *exec.Cmd) {
	handle := l.Fd()

	_ = windows.SetHandleInformation(windows.Handle(handle),
		windows.HANDLE_FLAG_INHERIT, windows.HANDLE_FLAG_INHERIT)

	if command.SysProcAttr == nil {
		command.SysProcAttr = new(syscall.SysProcAttr)
	}

	command.SysProcAttr.AdditionalInheritedHandles = append(
		command.SysProcAttr.AdditionalInheritedHandles, syscall.Handle(handle),
	)
}
