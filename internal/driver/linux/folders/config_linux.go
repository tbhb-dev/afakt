// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package folders

import (
	"path/filepath"
	"slices"
	"strings"

	"go.tbhb.dev/afakt/internal/driver/folders"
)

// AllowRelativeAssets refuses a relative folder for the assets.
func (Resolver) AllowRelativeAssets() bool { return false }

// HostConfigFiles lists the files of XDG_CONFIG_DIRS, and then the user's. It
// ignores relative folders.
func (Resolver) HostConfigFiles(lookup folders.Lookup) ([]string, error) {
	system, _ := lookup("XDG_CONFIG_DIRS")
	dirs := systemDirs(system)

	user, _ := lookup("XDG_CONFIG_HOME")
	if !filepath.IsAbs(user) {
		home, _ := lookup("HOME")
		user = filepath.Join(home, ".config")
	}

	if filepath.IsAbs(user) {
		dirs = append(dirs, user)
	}

	for index, dir := range dirs {
		dirs[index] = filepath.Join(dir, "afakt", "config.toml")
	}

	return dirs, nil
}

// systemDirs returns the least important folder first. XDG_CONFIG_DIRS starts
// with the most important one.
func systemDirs(raw string) []string {
	var dirs []string

	for dir := range strings.SplitSeq(raw, ":") {
		if filepath.IsAbs(dir) {
			dirs = append(dirs, dir)
		}
	}

	if len(dirs) == 0 {
		return []string{"/etc/xdg"}
	}

	slices.Reverse(dirs)

	return dirs
}
