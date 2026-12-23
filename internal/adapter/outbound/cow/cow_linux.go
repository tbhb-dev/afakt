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

// clone uses FICLONE, which some Linux file systems offer, such as Btrfs and XFS.
func clone(source *os.File, dest string) error {
	//nolint:gosec // The caller's own path.
	target, err := os.OpenFile(dest, os.O_CREATE|os.O_EXCL|os.O_WRONLY, private)
	if err != nil {
		return errors.Join(err)
	}

	err = unix.IoctlFileClone(int(target.Fd()), int(source.Fd()))

	err = errors.Join(err, target.Close())
	if err == nil {
		return nil
	}

	_ = os.Remove(dest)

	for _, unable := range []error{unix.EOPNOTSUPP, unix.ENOTTY, unix.EXDEV, unix.EINVAL} {
		if errors.Is(err, unable) {
			return errNoClone
		}
	}

	return errors.Join(err)
}

func sparse(*os.File) error { return nil }
