// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vendortool

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"go.tbhb.dev/afakt/internal/app/secrets"
	"go.tbhb.dev/afakt/internal/driver/files/host"
)

const (
	separator   = string(filepath.Separator)
	othersWrite = 0o022
	maxLinks    = 40 // As many as Linux follows.
)

// trustedPath returns the absolute path without its symbolic links. It refuses a path
// that a user other than root and this one could lead somewhere else, now or later.
func trustedPath(path string) (string, error) {
	current, rest, links := separator, strings.Split(path, separator), 0

	for len(rest) > 0 {
		next := filepath.Join(current, rest[0])
		rest = rest[1:]

		info, err := os.Lstat(next)
		if err != nil {
			return "", fmt.Errorf("inspect the folder: %w", err)
		}

		owner, known := host.Owner(info)
		if unsafe(owner, known, info.Mode()) {
			return "", fmt.Errorf("%q isn't safe from other users: %w", next, secrets.ErrOpenFolder)
		}

		if info.Mode().Type() != fs.ModeSymlink {
			current = next

			continue
		}

		if links++; links > maxLinks {
			return "", fmt.Errorf("%q has too many links: %w", path, os.ErrInvalid)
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

// unsafe refuses an owner that the system can't name, because nothing then says whose it is.
func unsafe(owner int, known bool, mode fs.FileMode) bool {
	return !known || replaceable(owner, mode)
}

// replaceable says that a user other than root and this one owns the file, or can
// replace what's in the folder. In a sticky folder, such as /tmp, only the owner of an
// entry can do that. The mode of a link means nothing.
func replaceable(owner int, mode fs.FileMode) bool {
	return owner != 0 && owner != os.Geteuid() ||
		mode.Type() != fs.ModeSymlink && mode.Perm()&othersWrite != 0 && mode&fs.ModeSticky == 0
}
