// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package config

import "path/filepath"

// Storage selects the folder for workload assets.
type Storage struct {
	Assets string `toml:"assets"`
}

// MacSystemConfig is the machine-wide configuration file on macOS.
const MacSystemConfig = "/Library/Application Support/dev.afakt/config.toml"

// MacSupport holds the user's configuration and persistent data on macOS.
func MacSupport(home string) string {
	return filepath.Join(home, "Library", "Application Support", "dev.afakt")
}

// LocalAssets reads the workload folder without applying server flags or addresses.
func LocalAssets(lookup func(string) (string, bool)) (string, error) {
	if assets, _ := lookup("AFAKT_VM_ASSETS"); assets != "" {
		return assets, nil
	}

	skip, err := skipUserConfig(nil, lookup)
	if err != nil {
		return "", err
	}

	var cfg Config

	err = cfg.files(lookup, skip)

	return cfg.Storage.Assets, err
}
