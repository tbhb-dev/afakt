// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmfiles

import (
	"fmt"
	"os"
	"syscall"

	"golang.org/x/sys/windows"
)

// Host is the shape that this system's hypervisor takes.
func Host() Shape { return FixedVHD }

// check refuses a file that Windows doesn't attach as a disk. A new file takes
// over the compression and the encryption of its folder.
func check(path string) error {
	const refused = windows.FILE_ATTRIBUTE_SPARSE_FILE | windows.FILE_ATTRIBUTE_COMPRESSED |
		windows.FILE_ATTRIBUTE_ENCRYPTED

	info, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("check a file for the VM: %w", err)
	}

	data, ok := info.Sys().(*syscall.Win32FileAttributeData)
	if !ok || data.FileAttributes&refused != 0 {
		return fmt.Errorf("%s is sparse, compressed or encrypted, and Windows attaches no such "+
			"disk: turn off compression and encryption for its folder: %w", path, os.ErrInvalid)
	}

	return nil
}
