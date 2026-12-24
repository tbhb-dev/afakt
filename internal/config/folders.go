// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package config

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
)

// Folders separates workload data from history, logs and disposable files.
// An empty path means that no absolute base was available.
type Folders struct {
	SystemConfig, UserConfig            string
	ServiceState, ServiceLogs           string
	Assets, State, Logs, Cache, Runtime string
	Store                               string // Empty keeps the embedded database in memory.
	Link                                string // The socket for supervisors. Empty means none.
	RuntimeFallback                     bool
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
// name stays empty if ServerSocket fails.
func (c *Config) setSocket() {
	if defaultSocket && c.Server.Socket == "" &&
		slices.Contains(c.Server.UnauthenticatedBinds, "unix") {
		c.Server.Socket, _ = c.Folders.ServerSocket()
	}
}

// ServerSocket returns the path of the server's default socket. It's an error if
// there's no folder for it, or if the path is too long.
func (f *Folders) ServerSocket() (string, error) {
	if f.Runtime == "" {
		return "", fmt.Errorf("no folder for the server's socket: %w", os.ErrInvalid)
	}

	path := filepath.Join(f.Runtime, "server.sock")

	err := CheckSocket(path)
	if err != nil {
		return "", err
	}

	return path, nil
}

// CheckSocket refuses a path that's too long for a Unix socket on this system.
func CheckSocket(path string) error {
	if len(path) > socketLimit {
		return fmt.Errorf("socket %q exceeds %d bytes: %w", path, socketLimit, os.ErrInvalid)
	}

	return nil
}

const privateMode = 0o700

// PrepareDirectory creates a private directory. On Unix it also refuses a
// symbolic link or another user's directory, and sets the mode to 0700.
func PrepareDirectory(path string) error {
	err := os.MkdirAll(path, privateMode)
	if err != nil {
		return fmt.Errorf("create directory: %w", err)
	}

	return checkDirectory(path)
}
