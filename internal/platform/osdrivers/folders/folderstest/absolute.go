// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package folderstest

import (
	"fmt"
	"os"
	"path/filepath"
)

const rootMode = 0o700 // For a /tmp that isn't there yet.

// Absolute makes a new folder with a whole path that's short enough for a socket in it,
// which a test's own folder isn't, and which [Short] doesn't give on Windows. The caller
// removes it. On Windows, others may be able to open it, so a socket that has to be private
// belongs in a folder below it.
func Absolute() (string, error) {
	root, err := filepath.Abs("/tmp")
	if err == nil {
		err = os.MkdirAll(root, rootMode) // Windows may have no /tmp yet.
	}

	if err != nil {
		return "", fmt.Errorf("make the folder of temporary folders: %w", err)
	}

	folder, err := os.MkdirTemp(root, "a")
	if err != nil {
		return "", fmt.Errorf("make a short folder: %w", err)
	}

	return folder, nil
}
