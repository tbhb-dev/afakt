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
)

// Holding the lock means having the file open with a restrictive share mode. A
// child can inherit such a handle. It couldn't inherit a LockFileEx lock, which
// is tied to the process that took it.
func tryLock(path string, mode Mode) (*Lock, error) {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, fmt.Errorf("lock: %w", err)
	}

	// Always share deletion, so that a locked workload folder can be removed. Sharing
	// reads lets anybody read a locked file, as on Linux and macOS. A shared lock still
	// excludes an exclusive one, which asks to write.
	access := uint32(windows.GENERIC_READ)
	share := uint32(windows.FILE_SHARE_DELETE | windows.FILE_SHARE_READ)

	if mode == Exclusive {
		access |= windows.GENERIC_WRITE
	}

	handle, err := windows.CreateFile(name, access, share, nil,
		windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if errors.Is(err, windows.ERROR_SHARING_VIOLATION) {
		return nil, ErrLocked
	}

	if err != nil {
		return nil, fmt.Errorf("lock: %w", err)
	}

	return &Lock{os.NewFile(uintptr(handle), path)}, nil
}

func waitLock(ctx context.Context, path string, mode Mode) (*Lock, error) {
	var held *Lock

	err := Poll(ctx, func() error {
		var err error

		held, err = tryLock(path, mode)

		return err
	})

	return held, err
}

// Unlock closes this process's handle. A child that ShareWith named keeps its own.
// On Linux and macOS, that child loses the lock, so use Close to leave it to the child.
func (l *Lock) Unlock() error {
	err := l.Close()
	if err != nil {
		return fmt.Errorf("unlock: %w", err)
	}

	return nil
}

// Replace gives the file of an [Exclusive] lock the content data. It writes through
// the lock's own handle, because Windows lets no other handle write.
func (l *Lock) Replace(data []byte) error {
	err := l.file.Truncate(0)
	if err == nil {
		_, err = l.file.WriteAt(data, 0)
	}

	return errors.Join(err)
}

// ShareWith passes the lock to command, which then holds it for as long as it
// runs. Call it before command starts.
func (l *Lock) ShareWith(command *exec.Cmd) {
	handle := l.file.Fd()

	_ = windows.SetHandleInformation(windows.Handle(handle),
		windows.HANDLE_FLAG_INHERIT, windows.HANDLE_FLAG_INHERIT)

	if command.SysProcAttr == nil {
		command.SysProcAttr = new(syscall.SysProcAttr)
	}

	command.SysProcAttr.AdditionalInheritedHandles = append(
		command.SysProcAttr.AdditionalInheritedHandles, syscall.Handle(handle),
	)
}
