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

func (c *Config) host(lookup func(string) (string, bool)) error {
	dirs, _ := lookup("XDG_CONFIG_DIRS")
	system := "/etc/xdg"

	for dir := range strings.SplitSeq(dirs, ":") {
		if filepath.IsAbs(dir) {
			system = dir

			break
		}
	}

	err := c.read(filepath.Join(system, "afakt", "config.toml"), "host", false)
	if err != nil {
		return err
	}

	user, _ := lookup("XDG_CONFIG_HOME")
	if !filepath.IsAbs(user) {
		home, _ := lookup("HOME")
		user = filepath.Join(home, ".config")
	}

	if filepath.IsAbs(user) {
		err := c.read(filepath.Join(user, "afakt", "config.toml"), "host", false)
		if err != nil {
			return err
		}
	}

	return nil
}
