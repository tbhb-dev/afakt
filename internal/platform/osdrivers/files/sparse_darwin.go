// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package files

import (
	"errors"
	"os"

	"golang.org/x/sys/unix"
)

// The clone keeps the mode of source.
func cloneFile(source *os.File, dest string) error {
	err := unix.Fclonefileat(int(source.Fd()), unix.AT_FDCWD, dest, 0)
	if errors.Is(err, unix.ENOTSUP) || errors.Is(err, unix.EXDEV) {
		return ErrNoClone
	}

	return errors.Join(err)
}
