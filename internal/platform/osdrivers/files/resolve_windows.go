// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package files

import (
	"fmt"
	"strings"

	"golang.org/x/sys/windows"
)

// Windows says where an open file is. [filepath.EvalSymlinks] fails for a path
// through a junction.
func resolve(path string) (string, error) {
	const doing = "resolve path"

	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return "", wrap(doing, err)
	}

	// No access rights: asking for a name needs none, also for a running program.
	handle, err := windows.CreateFile(name, 0,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil,
		windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		return "", fmt.Errorf("%s %q: %w", doing, path, err)
	}

	defer func() { _ = windows.CloseHandle(handle) }()

	size := uint32(windows.MAX_PATH)

	for {
		buffer := make([]uint16, size)

		length, err := windows.GetFinalPathNameByHandle(handle, &buffer[0], size, 0)
		if err != nil {
			return "", fmt.Errorf("%s %q: %w", doing, path, err)
		}

		// A longer name gives the room that it needs.
		if length < size {
			return plainPath(windows.UTF16ToString(buffer[:length])), nil
		}

		size = length
	}
}

// plainPath takes off the prefix that GetFinalPathNameByHandle puts on a path.
func plainPath(path string) string {
	if share, found := strings.CutPrefix(path, `\\?\UNC\`); found {
		return `\\` + share
	}

	return strings.TrimPrefix(path, `\\?\`)
}
