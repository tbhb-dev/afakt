// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package folder

import (
	"fmt"
	"path/filepath"

	"go.tbhb.dev/afakt/internal/driver/folders"
)

// Own returns the operator's own folder for the assets, with the database in
// it, or no folders at all. AssetsEnv wins over assets, which a config file set.
func Own(lookup folders.Lookup, assets string) folders.Folders {
	var own folders.Folders

	if override, _ := lookup(folders.AssetsEnv); override != "" {
		assets = override
	}

	if assets != "" {
		own.Assets, own.Store = assets, filepath.Join(assets, "run")
	}

	return own
}

// Local resolves the folders for local workloads. In the operator's own folder
// for the assets, their state is in a folder of its own, and they have no logs.
func Local(resolver folders.Resolver, lookup folders.Lookup, assets string) (folders.Folders, error) {
	found, err := resolver.Resolve(lookup, assets, true)
	if err != nil {
		return found, err //nolint:wrapcheck // The driver says what it couldn't resolve.
	}

	own := Own(lookup, assets)
	if own.Assets == "" {
		return found, nil
	}

	found.Assets, err = filepath.Abs(own.Assets)
	if err != nil {
		return found, fmt.Errorf("find the folder for the assets: %w", err)
	}

	found.State, found.Logs = filepath.Join(found.Assets, "local"), ""

	return found, nil
}
