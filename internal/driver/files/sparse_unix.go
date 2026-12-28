// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build unix

package files

import (
	"errors"
	"fmt"
	"io"
	"os"
	"syscall"

	"golang.org/x/sys/unix"
)

// Tells the errortype analyzer that unix.Errno is compared by value.
var _ error = unix.Errno(0)

// A file needs no mark here to have holes.
func markSparse(*os.File) error { return nil }

func nextData(file *os.File, offset int64) (int64, error) {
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

func used(info os.FileInfo) int64 {
	// The blocks of a file are counted in units of 512 bytes.
	const block = 512

	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return 0
	}

	return stat.Blocks * block
}
