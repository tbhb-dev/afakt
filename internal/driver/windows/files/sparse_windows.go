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

	"go.tbhb.dev/afakt/internal/driver/files"
)

// Tells the errortype analyzer that windows.Errno is compared by value.
var _ error = windows.Errno(0)

// rangeSize is the size of Windows's FILE_ALLOCATED_RANGE_BUFFER.
const rangeSize = 16

// CloneFile always asks for a copy of the data, because NTFS has no clone.
func (FS) CloneFile(*os.File, string) error { return files.ErrNoClone }

// MarkSparse marks file as sparse. Without the mark, Windows stores every byte of it.
func (FS) MarkSparse(file *os.File) error {
	var size uint32

	return errors.Join(windows.DeviceIoControl(
		windows.Handle(file.Fd()), windows.FSCTL_SET_SPARSE, nil, 0, nil, 0, &size, nil,
	))
}

// NextData returns the first offset at or after offset where file holds data, and
// [io.EOF] when there's none.
func (FS) NextData(file *os.File, offset int64) (int64, error) {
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

// Used returns the size of the file of info. Windows doesn't say there how much
// of a sparse file is allocated.
func (FS) Used(info os.FileInfo) int64 { return info.Size() }
