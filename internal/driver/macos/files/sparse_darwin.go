// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package files

import (
	"errors"
	"fmt"
	"io"
	"os"
	"syscall"

	"golang.org/x/sys/unix"

	"go.tbhb.dev/afakt/internal/driver/files"
)

// Tells the errortype analyzer that unix.Errno is compared by value.
var _ error = unix.Errno(0)

// CloneFile makes the new file dest, which keeps the mode of source.
func (FS) CloneFile(source *os.File, dest string) error {
	err := unix.Fclonefileat(int(source.Fd()), unix.AT_FDCWD, dest, 0)
	if errors.Is(err, unix.ENOTSUP) || errors.Is(err, unix.EXDEV) {
		return files.ErrNoClone
	}

	return errors.Join(err)
}

// MarkSparse does nothing, because a file needs no mark here to have holes.
func (FS) MarkSparse(*os.File) error { return nil }

// NextData returns the first offset at or after offset where file holds data, and
// [io.EOF] when there's none. It can move the file's read and write position.
func (FS) NextData(file *os.File, offset int64) (int64, error) {
	next, err := unix.Seek(int(file.Fd()), offset, unix.SEEK_DATA)

	switch {
	case err == nil:
		return next, nil
	case errors.Is(err, unix.ENXIO):
		return 0, io.EOF
	case !errors.Is(err, unix.ENOTTY) && !errors.Is(err, unix.ENOTSUP):
		return 0, fmt.Errorf("find data: %w", err)
	}

	// This file system can't tell where the holes are, so all of the file is data.
	info, err := file.Stat()
	if err != nil {
		return 0, fmt.Errorf("find data: %w", err)
	}

	if offset >= info.Size() {
		return 0, io.EOF
	}

	return offset, nil
}

// Used returns the bytes that the file of info takes on its disk, which is less
// than its size when it has holes.
func (FS) Used(info os.FileInfo) int64 {
	// The blocks of a file are counted in units of 512 bytes.
	const block = 512

	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return 0
	}

	return stat.Blocks * block
}
