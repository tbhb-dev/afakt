// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package server

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"go.tbhb.dev/afakt/internal/driver/files/host"
)

const (
	separator   = string(filepath.Separator)
	othersWrite = 0o022
)

// trustedPath returns the absolute path without its symbolic links. It refuses a path
// that a user other than root and this one could lead somewhere else, now or later. The
// caller has opened the path before, so its links don't form a loop.
func trustedPath(path string) (string, error) {
	current, rest := separator, strings.Split(path, separator)

	for len(rest) > 0 {
		next := filepath.Join(current, rest[0])
		rest = rest[1:]

		info, err := os.Lstat(next)
		if err != nil {
			return "", fmt.Errorf("inspect the folder: %w", err)
		}

		owner, known := host.Owner(info)
		if !known || replaceable(owner, info.Mode()) {
			return "", fmt.Errorf("%q isn't safe from other users: %w", next, os.ErrPermission)
		}

		if info.Mode().Type() != fs.ModeSymlink {
			current = next

			continue
		}

		target, err := os.Readlink(next)
		if err != nil {
			return "", fmt.Errorf("follow the link: %w", err)
		}

		if filepath.IsAbs(target) {
			current = separator
		}

		rest = append(strings.Split(target, separator), rest...)
	}

	return current, nil
}

// replaceable says that a user other than root and this one owns the file, or can
// replace what's in the folder. In a sticky folder, such as /tmp, only the owner of an
// entry can do that. The mode of a link means nothing.
func replaceable(owner int, mode fs.FileMode) bool {
	return owner != 0 && owner != os.Geteuid() ||
		mode.Type() != fs.ModeSymlink && mode.Perm()&othersWrite != 0 && mode&fs.ModeSticky == 0
}
