// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package folders describes how a host system keeps afakt's folders and sockets.
// The package host picks the driver of the system that a program is built for.
package folders

import "context"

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

// Lookup returns the value of an environment variable, and if it's set.
type Lookup func(string) (string, bool)

// Resolver is what each system's driver offers.
type Resolver interface {
	// Resolve returns the host's folders. AssetsEnv wins over assets, which a
	// config file set. Windows leaves its own folders out unless local is set.
	Resolve(lookup Lookup, assets string, local bool) (Folders, error)
	// Local returns the folders for local workloads.
	Local(ctx context.Context, lookup Lookup, assets string) (Folders, error)
	// HostConfigFiles lists where the host keeps config files, with the least
	// important one first. A file may be missing.
	HostConfigFiles(lookup Lookup) ([]string, error)
	// AllowRelativeAssets says if a config file may name a relative folder for
	// the assets.
	AllowRelativeAssets() bool
	// PrepareDirectory creates a private directory. Linux and macOS also refuse
	// a symbolic link or another user's directory, and set the mode to 0700.
	PrepareDirectory(path string) error
	// CheckSocket refuses a path that the system can't give to a Unix socket.
	CheckSocket(path string) error
}
