// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package files

import (
	"errors"
	"os"

	"golang.org/x/sys/unix"
)

const privateFile = 0o600

// Some Linux file systems offer FICLONE, such as Btrfs and XFS.
func cloneFile(source *os.File, dest string) error {
	//nolint:gosec // The caller's own path.
	target, err := os.OpenFile(dest, os.O_CREATE|os.O_EXCL|os.O_WRONLY, privateFile)
	if err != nil {
		return errors.Join(err)
	}

	err = errors.Join(unix.IoctlFileClone(int(target.Fd()), int(source.Fd())), target.Close())
	if err == nil {
		return nil
	}

	_ = os.Remove(dest)

	for _, unable := range []error{unix.EOPNOTSUPP, unix.ENOTTY, unix.EXDEV, unix.EINVAL} {
		if errors.Is(err, unable) {
			return ErrNoClone
		}
	}

	return errors.Join(err)
}
