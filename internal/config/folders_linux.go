// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package config

import "path/filepath"

// Folders resolves the host files and the user's XDG directories.
func (*Config) Folders(lookup func(string) (string, bool)) (Folders, error) {
	paths := configFiles(lookup)
	home, _ := lookup("HOME")
	dir := func(name, fallback string) string {
		base, _ := lookup(name)
		if filepath.IsAbs(base) {
			return filepath.Join(base, "afakt")
		}

		if fallback != "" && filepath.IsAbs(home) {
			return filepath.Join(home, fallback, "afakt")
		}

		return ""
	}
	paths.Assets = dir("XDG_DATA_HOME", ".local/share")
	paths.State = dir("XDG_STATE_HOME", ".local/state")
	paths.Logs = paths.State
	paths.Cache = dir("XDG_CACHE_HOME", ".cache")
	paths.Runtime = dir("XDG_RUNTIME_DIR", "")

	return paths, nil
}
