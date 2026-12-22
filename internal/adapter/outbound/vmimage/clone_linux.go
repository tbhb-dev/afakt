// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmimage

import (
	"errors"
	"os"

	"golang.org/x/sys/unix"
)

// clone creates path with the content of source. The two share their blocks
// until one of them is written. It leaves nothing at path when it fails.
func clone(source *os.File, path string) error {
	//nolint:gosec // In a new folder beside the caller's own path.
	target, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, privateFile)
	if err != nil {
		return errors.Join(err)
	}

	err = errors.Join(unix.IoctlFileClone(int(target.Fd()), int(source.Fd())), target.Close())
	if err != nil {
		return errors.Join(err, os.Remove(path))
	}

	return nil
}
