// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package config

import (
	"context"

	"go.tbhb.dev/afakt/internal/driver/folders"
	"go.tbhb.dev/afakt/internal/driver/folders/host"
)

// assetsEnv names the variable with the operator's own folder for the assets.
const assetsEnv = "AFAKT_STORAGE_ASSETS"

// LocalFolders resolves the folders for local workloads with the driver of this
// system.
func LocalFolders(
	ctx context.Context, lookup func(string) (string, bool),
) (folders.Folders, error) {
	return Loader{Folders: host.New()}.Local(ctx, lookup)
}

// Local loads workload settings without applying server flags or addresses. It
// reads no config file if the environment names the folder for the assets.
func (l Loader) Local(
	ctx context.Context, lookup func(string) (string, bool),
) (folders.Folders, error) {
	var cfg Config

	override, _ := lookup(assetsEnv)
	if override == "" {
		skip, err := skipUserConfig(nil, lookup)
		if err != nil {
			return folders.Folders{}, err
		}

		err = l.files(&cfg, lookup, skip)
		if err != nil {
			return folders.Folders{}, err
		}
	}

	assets := folders.Assets{File: cfg.Folders.Assets, Env: override}

	//nolint:wrapcheck // The driver says which folder is missing.
	return l.Folders.Local(ctx, lookup, assets)
}

// CheckSocket refuses a path that's too long for a Unix socket on this system.
func CheckSocket(path string) error {
	return host.New().CheckSocket(path) //nolint:wrapcheck // The driver names the path.
}

// PrepareDirectory creates a private directory. On Unix it also refuses a
// symbolic link or another user's directory, and sets the mode to 0700.
func PrepareDirectory(path string) error {
	return host.New().PrepareDirectory(path) //nolint:wrapcheck // The driver names the path.
}
