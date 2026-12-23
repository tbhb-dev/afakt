// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package cow

import (
	"errors"
	"os"

	"golang.org/x/sys/unix"
)

// Tells the errortype analyzer that unix.Errno is compared by value.
var _ error = unix.Errno(0)

func clone(source *os.File, dest string) error {
	err := unix.Fclonefileat(int(source.Fd()), unix.AT_FDCWD, dest, 0)
	if errors.Is(err, unix.ENOTSUP) || errors.Is(err, unix.EXDEV) {
		return errNoClone
	}

	return errors.Join(err)
}

func sparse(*os.File) error { return nil }
