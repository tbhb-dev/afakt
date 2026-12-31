// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package config

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/folders"
)

// assetsEnv names the variable with the operator's own folder for the assets.
const assetsEnv = "AFAKT_STORAGE_ASSETS"

// LocalFolders resolves the folders for local workloads with the driver of this
// system.
func LocalFolders(
	ctx context.Context, lookup func(string) (string, bool),
) (folders.Folders, error) {
	return Loader{Folders: folders.Resolver{}}.Local(ctx, lookup)
}

// managedFolder is the name of the folder of the workloads from the server, for
// their state and for their logs.
const managedFolder = "managed"

// ManagedFolders is [LocalFolders] for the workloads from the server.
func ManagedFolders(
	ctx context.Context, lookup func(string) (string, bool),
) (folders.Folders, error) {
	return Loader{Folders: folders.Resolver{}}.Managed(ctx, lookup)
}

// Managed is [Loader.Local] for the workloads from the server. Their state is beside
// that of local ones, and their logs have a folder of their own. Without a folder for
// logs, each workload's state has its log.
func (l Loader) Managed(
	ctx context.Context, lookup func(string) (string, bool),
) (folders.Folders, error) {
	paths, err := l.Local(ctx, lookup)
	if paths.State != "" {
		paths.State = filepath.Join(filepath.Dir(paths.State), managedFolder)
	}

	if paths.Logs != "" {
		paths.Logs = filepath.Join(paths.Logs, managedFolder)
	}

	return paths, err
}

// Local loads workload settings without applying server flags or addresses. It
// reads no config file if the environment names the folder for the assets.
func (l Loader) Local(
	ctx context.Context, lookup func(string) (string, bool),
) (folders.Folders, error) {
	var cfg Config

	cfg.Worker = defaultWorker() // A file's [worker] table is checked here too.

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

	return l.Folders.Local(ctx, lookup, assets)
}

// CheckSocket refuses a path that's too long for a Unix socket on this system.
func CheckSocket(path string) error {
	return folders.CheckSocket(path)
}

// CheckModelSocket refuses a path that can't be the server's socket for
// supervisors. It only looks at the path, and creates nothing.
func CheckModelSocket(path string) error {
	if path == "" {
		return fmt.Errorf("link.sock needs an absolute path for AFAKT_STORAGE_ASSETS: %w",
			os.ErrInvalid)
	}

	err := CheckSocket(path)
	if err != nil {
		return fmt.Errorf("%w: set AFAKT_STORAGE_ASSETS to a shorter absolute path, "+
			"or use a shorter HOME", err)
	}

	return nil
}

// ModelsEnabled reports whether the server can listen on the supervisors' socket.
func (c *Config) ModelsEnabled() bool {
	return c.Folders.Link != "" && slices.Contains(c.Server.UnauthenticatedBinds, "unix")
}
