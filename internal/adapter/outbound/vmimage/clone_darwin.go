// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmimage

import (
	"errors"
	"os"

	"golang.org/x/sys/unix"
)

// clone creates path with the content of source. The two share their blocks
// until one of them is written.
func clone(source *os.File, path string) error {
	return errors.Join(unix.Fclonefileat(int(source.Fd()), unix.AT_FDCWD, path, 0))
}
