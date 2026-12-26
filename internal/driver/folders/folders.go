// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package folders describes how a host system keeps afakt's folders and sockets.
// The package host picks the driver of the system that a program is built for.
package folders

import (
	"context"
	"fmt"
	"net"
	"os"
)

// PrivateMode gives a directory to its owner alone.
const PrivateMode os.FileMode = 0o700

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
	// ListenSocket opens a Unix socket at path. Linux and macOS give it to this
	// account alone, replace one that nothing answers on if it's this account's in
	// a private folder, and refuse any other file.
	ListenSocket(ctx context.Context, path string) (net.Listener, error)
}

// Create makes a directory and its missing parents with PrivateMode.
func Create(path string) error {
	err := os.MkdirAll(path, PrivateMode)
	if err != nil {
		return fmt.Errorf("create directory: %w", err)
	}

	return nil
}

// LimitSocket refuses a socket's path that has more than limit bytes.
func LimitSocket(path string, limit int) error {
	if len(path) > limit {
		return fmt.Errorf("socket %q has %d bytes and exceeds the %d-byte limit: %w",
			path, len(path), limit, os.ErrInvalid)
	}

	return nil
}
