// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package files

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"

	"golang.org/x/sys/windows"
)

// Tells the errortype analyzer that windows.Errno is compared by value.
var _ error = windows.Errno(0)

// rangeSize is the size of Windows's FILE_ALLOCATED_RANGE_BUFFER.
const rangeSize = 16

// NTFS has no clone.
func cloneFile(*os.File, string) error { return ErrNoClone }

// Without the mark, Windows stores every byte of the file.
func markSparse(file *os.File) error {
	var size uint32

	return errors.Join(windows.DeviceIoControl(
		windows.Handle(file.Fd()), windows.FSCTL_SET_SPARSE, nil, 0, nil, 0, &size, nil,
	))
}

// Windows leaves out data that's written but not on the disk yet. So a hole counts only
// after a flush, and without one the file is read from offset.
func nextData(file *os.File, offset int64) (int64, error) {
	next, err := allocated(file, offset)
	if err == nil && next == offset || err != nil && !errors.Is(err, io.EOF) {
		return next, err
	}

	info, err := file.Stat()
	if err != nil {
		return 0, fmt.Errorf("find data: %w", err)
	}

	if offset >= info.Size() || flush(file) == nil {
		return allocated(file, offset)
	}

	return offset, nil
}

// flush writes to the disk what Windows still has of file in memory. That takes the
// right to write, so it opens the file once more. Until it's done, a program that opens
// the file without sharing it for writing gets a sharing violation.
func flush(file *os.File) error {
	// golang.org/x/sys doesn't have this function.
	reopen := windows.NewLazySystemDLL("kernel32.dll").NewProc("ReOpenFile")

	handle, _, err := reopen.Call(file.Fd(), windows.GENERIC_WRITE,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, 0)
	if windows.Handle(handle) == windows.InvalidHandle {
		return errors.Join(err)
	}

	return errors.Join(
		windows.FlushFileBuffers(
			windows.Handle(handle),
		),
		windows.CloseHandle(windows.Handle(handle)),
	)
}

// allocated returns where the next part of file starts that has room on the disk.
func allocated(file *os.File, offset int64) (int64, error) {
	info, err := file.Stat()
	if err != nil {
		return 0, fmt.Errorf("find data: %w", err)
	}

	// Past the end, the call would get a negative length.
	if offset >= info.Size() {
		return 0, io.EOF
	}

	// Windows takes and returns a FILE_ALLOCATED_RANGE_BUFFER: an offset and a length.
	var (
		query, answer [rangeSize]byte
		first         [2]int64
		size          uint32
	)

	_, err = binary.Encode(query[:], binary.LittleEndian, [2]int64{offset, info.Size() - offset})
	if err != nil {
		return 0, fmt.Errorf("find data: %w", err)
	}

	err = windows.DeviceIoControl(windows.Handle(file.Fd()), windows.FSCTL_QUERY_ALLOCATED_RANGES,
		&query[0], rangeSize, &answer[0], rangeSize, &size, nil)
	// There's room for one range only, so more of them is no failure.
	if err != nil && !errors.Is(err, windows.ERROR_MORE_DATA) {
		return 0, fmt.Errorf("find data: %w", err)
	}

	if size == 0 {
		return 0, io.EOF
	}

	_, err = binary.Decode(answer[:], binary.LittleEndian, &first)
	if err != nil {
		return 0, fmt.Errorf("find data: %w", err)
	}

	// A range is made of whole clusters, so it can start before offset.
	return max(first[0], offset), nil
}

// Windows doesn't say here how much of a sparse file is allocated.
func used(info os.FileInfo) int64 { return info.Size() }
