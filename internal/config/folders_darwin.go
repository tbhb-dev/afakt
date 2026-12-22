// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package config

import "path/filepath"

// Folders preserves the host file search and resolves user Library directories.
func (*Config) Folders(lookup func(string) (string, bool)) (Folders, error) {
	paths := configFiles(lookup)
	if home, _ := lookup("HOME"); filepath.IsAbs(home) {
		library := filepath.Join(home, "Library")
		paths.Assets = filepath.Join(library, "Application Support", "dev.afakt")
		paths.State = filepath.Join(paths.Assets, "state")
		paths.Logs = filepath.Join(library, "Logs", "dev.afakt")
		paths.Cache = filepath.Join(library, "Caches", "dev.afakt")
	}

	return paths, nil
}
