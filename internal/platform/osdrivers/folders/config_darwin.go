// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package folders

import "path/filepath"

const allowRelativeAssets = true

// hostConfigFiles lists the file for all users, and then the user's. Without an
// absolute HOME, there's no user's file.
func hostConfigFiles(lookup Lookup, family string) ([]string, error) {
	file := filepath.Join("Library/Application Support", "dev."+family, "config.toml")
	files := []string{"/" + file}

	home, _ := lookup("HOME")
	if filepath.IsAbs(home) {
		files = append(files, filepath.Join(home, file))
	}

	return files, nil
}
