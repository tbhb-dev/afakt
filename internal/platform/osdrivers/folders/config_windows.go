// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package folders

import (
	"fmt"
	"path/filepath"

	"golang.org/x/sys/windows"
)

const allowRelativeAssets = true

// hostConfigFiles lists the file for all users, and then the user's. It asks
// Windows for both folders, and ignores the environment.
func hostConfigFiles(_ Lookup, family string) ([]string, error) {
	return configFiles(windows.KnownFolderPath, family)
}

func configFiles(
	known func(*windows.KNOWNFOLDERID, uint32) (string, error),
	family string,
) ([]string, error) {
	system, err := known(windows.FOLDERID_ProgramData, 0)
	if err != nil {
		return nil, fmt.Errorf("resolve ProgramData: %w", err)
	}

	user, err := known(windows.FOLDERID_RoamingAppData, 0)
	if err != nil {
		return nil, fmt.Errorf("resolve RoamingAppData: %w", err)
	}

	return []string{
		filepath.Join(system, family, "config.toml"),
		filepath.Join(user, family, "config.toml"),
	}, nil
}
