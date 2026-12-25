// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package config

import (
	"context"

	"go.tbhb.dev/afakt/internal/driver/folders"
	"go.tbhb.dev/afakt/internal/driver/folders/host"
)

// Folders are the host's folders for afakt.
type Folders = folders.Folders

// LocalFolders resolves the folders for local workloads with the driver of this
// system.
func LocalFolders(ctx context.Context, lookup func(string) (string, bool)) (Folders, error) {
	return Loader{Folders: host.New()}.Local(ctx, lookup)
}

// Local loads workload settings without applying server flags or addresses. It
// reads no config file if the environment names the folder for the assets.
func (l Loader) Local(ctx context.Context, lookup func(string) (string, bool)) (Folders, error) {
	var cfg Config

	if assets, _ := lookup(folders.AssetsEnv); assets == "" {
		skip, err := skipUserConfig(nil, lookup)
		if err != nil {
			return Folders{}, err
		}

		err = l.files(&cfg, lookup, skip)
		if err != nil {
			return Folders{}, err
		}
	}

	//nolint:wrapcheck // The driver says which folder is missing.
	return l.Folders.Local(ctx, lookup, cfg.Folders.Assets)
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
