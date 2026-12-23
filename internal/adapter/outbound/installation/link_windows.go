// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package installation

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/Microsoft/go-winio"
	"golang.org/x/sys/windows"
)

// setLink points the directory junction link at the folder target in one step.
// A rename can't replace a folder, so an existing junction gets a new target in
// place. A new one is made aside and renamed, so that it's never empty.
func setLink(link, target string) error {
	_, err := os.Lstat(link)
	if errors.Is(err, os.ErrNotExist) {
		next := filepath.Join(filepath.Dir(link), ".next")

		err = errors.Join(os.RemoveAll(next), os.Mkdir(next, folderMode))
		if err == nil {
			err = junction(next, target)
		}

		if err == nil {
			err = os.Rename(next, link)
		}
	} else if err == nil {
		err = junction(link, target)
	}

	if err != nil {
		return fmt.Errorf("switch %s: %w", link, err)
	}

	return nil
}

// junction makes the empty folder or the junction at path lead to target.
func junction(path, target string) error {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return fmt.Errorf("junction: %w", err)
	}

	handle, err := windows.CreateFile(
		name,
		windows.GENERIC_WRITE,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil,
		windows.OPEN_EXISTING,
		windows.FILE_FLAG_OPEN_REPARSE_POINT|windows.FILE_FLAG_BACKUP_SEMANTICS,
		0,
	)
	if err != nil {
		return fmt.Errorf("junction: %w", err)
	}

	data := winio.EncodeReparsePoint(
		&winio.ReparsePoint{Target: target, IsMountPoint: true, IsLxSymlink: false},
	)

	var returned uint32

	err = windows.DeviceIoControl(handle, windows.FSCTL_SET_REPARSE_POINT,
		&data[0], uint32(len(data)), nil, 0, &returned, nil)

	err = errors.Join(err, windows.CloseHandle(handle))
	if err != nil {
		return fmt.Errorf("junction: %w", err)
	}

	return nil
}

// syncFolder does nothing: Windows can't flush a folder through this handle, and
// NTFS journals its entries.
func syncFolder(string) error { return nil }
