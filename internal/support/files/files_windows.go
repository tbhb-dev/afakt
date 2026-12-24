// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package files

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const pollLock = 20 * time.Millisecond

// Tells the errortype analyzer that windows.Errno is compared by value.
var _ error = windows.Errno(0)

// allocatedRange is Windows's FILE_ALLOCATED_RANGE_BUFFER.
type allocatedRange struct{ offset, length int64 }

// NextData returns the first offset at or after offset where file holds data, and
// [io.EOF] when there's none.
func NextData(file *os.File, offset int64) (int64, error) {
	info, err := file.Stat()
	if err != nil {
		return 0, fmt.Errorf("find data: %w", err)
	}

	// Past the end, the call would get a negative length.
	if offset >= info.Size() {
		return 0, io.EOF
	}

	query := allocatedRange{offset: offset, length: info.Size() - offset}

	var (
		first allocatedRange
		size  uint32
	)

	err = windows.DeviceIoControl(windows.Handle(file.Fd()), windows.FSCTL_QUERY_ALLOCATED_RANGES,
		(*byte)(unsafe.Pointer(&query)), uint32(unsafe.Sizeof(query)),
		(*byte)(unsafe.Pointer(&first)), uint32(unsafe.Sizeof(first)), &size, nil)
	// There's room for one range only, so more of them is no failure.
	if err != nil && !errors.Is(err, windows.ERROR_MORE_DATA) {
		return 0, fmt.Errorf("find data: %w", err)
	}

	if size == 0 {
		return 0, io.EOF
	}

	// A range is made of whole clusters, so it can start before offset.
	return max(first.offset, offset), nil
}

// TryLock takes the lock on the file at path without waiting. It returns
// [ErrLocked] when someone else holds it.
//
// Holding the lock means having the file open with a restrictive share mode. A
// child can inherit such a handle. It couldn't inherit a LockFileEx lock, which
// is tied to the process that took it.
func TryLock(path string, mode Mode) (*Lock, error) {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, fmt.Errorf("lock: %w", err)
	}

	// Always share deletion, so that a locked workload folder can be removed.
	access, share := uint32(windows.GENERIC_READ), uint32(windows.FILE_SHARE_DELETE)
	if mode == Shared {
		share |= windows.FILE_SHARE_READ
	} else {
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

	return &Lock{file: os.NewFile(uintptr(handle), path)}, nil
}

// WaitLock blocks until it has the lock on the file at path. It returns
// [os.ErrNotExist] if the file is gone before it can open it.
func WaitLock(path string, mode Mode) (*Lock, error) {
	for {
		lock, err := TryLock(path, mode)
		if !errors.Is(err, ErrLocked) {
			return lock, err
		}

		time.Sleep(pollLock) // There's nothing to block on.
	}
}

// Unlock closes this process's handle. A child that [Lock.ShareWith] named keeps
// its own.
func (l *Lock) Unlock() error { return l.Close() }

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

// Used returns the size of the file of info. Windows doesn't say there how much
// of a sparse file is allocated.
func Used(info os.FileInfo) int64 { return info.Size() }

// OwnedDir makes folder unless it exists, refuses a link or a file in its place,
// and closes it as [MakePrivate] does. Its parent must exist.
func OwnedDir(folder string) error {
	err := os.Mkdir(folder, 0) // Windows doesn't use the mode.
	if err != nil && !errors.Is(err, os.ErrExist) {
		return wrap("make folder", err)
	}

	info, err := os.Lstat(folder)
	if err != nil {
		return wrap("inspect folder", err)
	}

	if !info.IsDir() {
		return fmt.Errorf("%q isn't a folder: %w", folder, os.ErrPermission)
	}

	return MakePrivate(folder)
}

// CheckOwnedDir fails, because this package can't tell who can open a folder on Windows.
func CheckOwnedDir(string) error { return errors.ErrUnsupported }

// SocketOwner fails, because this package can't tell the user of a socket on Windows.
func SocketOwner(string) (int, error) { return 0, errors.ErrUnsupported }

// MakePrivate makes folder, or closes it to other accounts if it exists. This
// account, SYSTEM and Administrators get full control, as in a profile folder.
// SYSTEM's services start the VMs.
func MakePrivate(folder string) error {
	const doing = "make a private folder"

	err := os.MkdirAll(folder, 0) // Windows doesn't use the mode.
	if err != nil {
		return wrap(doing, err)
	}

	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return wrap("find this account", err)
	}

	// "P" cuts off what the folder above grants. "OICI" covers what's made inside.
	rights, err := windows.SecurityDescriptorFromString(
		"D:P(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)(A;OICI;FA;;;" + user.User.Sid.String() + ")",
	)
	if err != nil {
		return wrap(doing, err)
	}

	list, _, err := rights.DACL()
	if err != nil {
		return wrap(doing, err)
	}

	return wrap(doing, windows.SetNamedSecurityInfo(
		folder, windows.SE_FILE_OBJECT,
		windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION,
		nil, nil, list, nil,
	))
}
