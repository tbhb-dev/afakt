// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build !windows

package config

import (
	"path/filepath"
	"strings"
)

// PlatformSettings holds file keys specific to this operating system.
type PlatformSettings struct{}

func configFiles(lookup func(string) (string, bool)) Folders {
	dirs, _ := lookup("XDG_CONFIG_DIRS")
	system := "/etc/xdg"

	for dir := range strings.SplitSeq(dirs, ":") {
		if filepath.IsAbs(dir) {
			system = dir

			break
		}
	}

	var paths Folders

	paths.SystemConfig = filepath.Join(system, "afakt", "config.toml")

	user, _ := lookup("XDG_CONFIG_HOME")
	if !filepath.IsAbs(user) {
		home, _ := lookup("HOME")
		user = filepath.Join(home, ".config")
	}

	if filepath.IsAbs(user) {
		paths.UserConfig = filepath.Join(user, "afakt", "config.toml")
	}

	return paths
}
