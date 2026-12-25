// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package folders

import (
	"fmt"
	"path/filepath"
)

// AssetsEnv names the variable with the operator's own folder for the assets.
const AssetsEnv = "AFAKT_STORAGE_ASSETS"

// Folders separates workload data from history, logs and disposable files.
// An empty path means that no absolute base was available.
type Folders struct {
	SystemConfig, UserConfig            string
	ServiceState, ServiceLogs           string
	Assets, State, Logs, Cache, Runtime string
	Store                               string // Empty keeps the embedded database in memory.
	Link                                string // The socket for supervisors. Empty means none.
	Socket                              string // The server's default socket. Empty means none.
}

// Own returns the operator's own folder for the assets, with the database in
// it, or no folders at all. AssetsEnv wins over assets, which a config file set.
func Own(lookup Lookup, assets string) Folders {
	var folders Folders

	if override, _ := lookup(AssetsEnv); override != "" {
		assets = override
	}

	if assets != "" {
		folders.Assets, folders.Store = assets, filepath.Join(assets, "run")
	}

	return folders
}

// Local resolves the folders for local workloads. In the operator's own folder
// for the assets, their state is in a folder of its own, and they have no logs.
func Local(resolver Resolver, lookup Lookup, assets string) (Folders, error) {
	folders, err := resolver.Resolve(lookup, assets, true)
	if err != nil {
		return folders, err //nolint:wrapcheck // The driver says what it couldn't resolve.
	}

	own := Own(lookup, assets)
	if own.Assets == "" {
		return folders, nil
	}

	folders.Assets, err = filepath.Abs(own.Assets)
	if err != nil {
		return folders, fmt.Errorf("find the folder for the assets: %w", err)
	}

	folders.State, folders.Logs = filepath.Join(folders.Assets, "local"), ""

	return folders, nil
}
