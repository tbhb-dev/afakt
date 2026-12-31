// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build unix

package programs

import (
	"fmt"
	"path/filepath"
)

// VendorFolders are where this computer has a vendor's program, in the order of the
// search. Without an absolute home, they're only the system's folders.
func VendorFolders(home string) []string {
	folders := []string{"/opt/homebrew/bin", "/usr/local/bin", "/usr/bin"}
	if filepath.IsAbs(home) {
		folders = append([]string{filepath.Join(home, ".local", "bin")}, folders...)
	}

	return folders
}

// Real returns path without the links in it.
func Real(path string) (string, error) {
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", fmt.Errorf("resolve %q: %w", path, err)
	}

	return resolved, nil
}

// Direct reports whether the system runs the file at path itself, without a shell that
// reads the arguments again.
func Direct(string) bool { return true }

// HomeEnvironment returns the environment of a program that has home as its user's
// folder and tmp for its temporary files, and the folders in home that it expects.
func HomeEnvironment(home, tmp string) ([]string, []string, error) {
	return []string{
		"HOME=" + home, "TMPDIR=" + tmp,
		"PATH=/usr/bin:/bin:/usr/sbin:/sbin", "LANG=en_US.UTF-8",
	}, nil, nil
}
