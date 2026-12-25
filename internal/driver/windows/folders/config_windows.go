// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package folders

import (
	"fmt"
	"path/filepath"

	"golang.org/x/sys/windows"

	"go.tbhb.dev/afakt/internal/driver/folders"
)

// AllowRelativeAssets accepts a relative folder for the assets.
func (Resolver) AllowRelativeAssets() bool { return true }

// HostConfigFiles lists the file for all users, and then the user's. It asks
// Windows for both folders, and ignores the environment.
func (Resolver) HostConfigFiles(folders.Lookup) ([]string, error) {
	return configFiles(windows.KnownFolderPath)
}

func configFiles(known func(*windows.KNOWNFOLDERID, uint32) (string, error)) ([]string, error) {
	system, err := known(windows.FOLDERID_ProgramData, 0)
	if err != nil {
		return nil, fmt.Errorf("resolve ProgramData: %w", err)
	}

	user, err := known(windows.FOLDERID_RoamingAppData, 0)
	if err != nil {
		return nil, fmt.Errorf("resolve RoamingAppData: %w", err)
	}

	return []string{
		filepath.Join(system, "afakt", "config.toml"),
		filepath.Join(user, "afakt", "config.toml"),
	}, nil
}
