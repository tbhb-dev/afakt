// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package cow

import (
	"errors"
	"os"

	"golang.org/x/sys/windows"
)

// Tells the errortype analyzer that windows.Errno is compared by value.
var _ error = windows.Errno(0)

// clone always asks for a copy of the data, because NTFS has no clone.
func clone(*os.File, string) error { return errNoClone }

// sparse marks file as sparse. Without the mark, Windows stores every byte of it.
func sparse(file *os.File) error {
	var size uint32

	return errors.Join(windows.DeviceIoControl(
		windows.Handle(file.Fd()), windows.FSCTL_SET_SPARSE, nil, 0, nil, 0, &size, nil,
	))
}
