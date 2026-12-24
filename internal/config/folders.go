// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package config

import (
	"path/filepath"
	"slices"

	"go.tbhb.dev/afakt/internal/driver/folders/host"
)

// Folders separates workload data from history, logs and disposable files.
// An empty path means that no absolute base was available.
type Folders struct {
	SystemConfig, UserConfig            string
	ServiceState, ServiceLogs           string
	Assets, State, Logs, Cache, Runtime string
	Store                               string // Empty keeps the embedded database in memory.
	Link                                string // The socket for supervisors. Empty means none.
}

// ResolveFolders applies environment overrides to the configured assets path.
func ResolveFolders(lookup func(string) (string, bool), assets string) (Folders, error) {
	return resolveFolders(lookup, assets, true)
}

func resolveFolders(
	lookup func(string) (string, bool),
	assets string,
	includeLocal bool,
) (Folders, error) {
	var folders Folders

	if override, _ := lookup("AFAKT_STORAGE_ASSETS"); override != "" {
		assets = override
	}

	if assets != "" {
		folders.Assets, folders.Store = assets, filepath.Join(assets, "run")
	}

	err := folders.platform(lookup, includeLocal)

	return folders, err
}

// setSocket names the server's socket where the system has a default one. The
// name stays empty when its path would be too long.
func (c *Config) setSocket() {
	socket := filepath.Join(c.Folders.Runtime, "server.sock")

	if defaultSocket && c.Server.Socket == "" && c.Folders.Runtime != "" &&
		slices.Contains(c.Server.UnauthenticatedBinds, "unix") && CheckSocket(socket) == nil {
		c.Server.Socket = socket
	}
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
