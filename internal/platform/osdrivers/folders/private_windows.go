// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package folders

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/files"
)

// makeDirectory gives a directory that it creates the access list of [files.MakePrivate],
// before anything is inside, and keeps one that's there as it is. Missing parents get the
// access rules of their own parents.
func makeDirectory(path string) error {
	path = filepath.Clean(path) // Otherwise a last separator changes what Stat looks at.

	_, err := os.Stat(path)
	if !errors.Is(err, fs.ErrNotExist) {
		return errors.Join(os.MkdirAll(path, privateMode)) // It fails unless path is a folder.
	}

	return errors.Join(files.MakePrivate(path))
}

// secure keeps the access rules of a directory that's there. makeDirectory has set those of
// a new one.
func secure(string) error { return nil }
