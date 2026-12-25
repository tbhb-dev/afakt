// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package folders

import (
	"fmt"
	"os"
	"path/filepath"

	"go.tbhb.dev/afakt/internal/driver/folders"
)

// AllowRelativeAssets accepts a relative folder for the assets.
func (Resolver) AllowRelativeAssets() bool { return true }

// HostConfigFiles lists the file for all users, and then the user's.
func (Resolver) HostConfigFiles(lookup folders.Lookup) ([]string, error) {
	home, _ := lookup("HOME")
	if !filepath.IsAbs(home) {
		return nil, fmt.Errorf("no absolute HOME: %w", os.ErrInvalid)
	}

	const file = "Library/Application Support/dev.afakt/config.toml"

	return []string{"/" + file, filepath.Join(home, file)}, nil
}
