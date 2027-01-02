// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package folders finds and creates afakt's folders on the system that a program is
// built for.
package folders

import (
	"context"
	"fmt"
	"os"
)

// privateMode gives a directory to its owner alone.
const privateMode os.FileMode = 0o700

// Lookup returns the value of an environment variable, and if it's set.
type Lookup func(string) (string, bool)

// Assets are the operator's own folders for the assets, or empty. Env wins over File.
type Assets struct {
	File string // From a config file.
	Env  string // From the environment.
}

// Home returns the user's home folder as getenv says it, or nothing without one.
func Home(getenv func(string) string) string { return getenv(homeVariable) }

// Resolver finds the folders of this system.
type Resolver struct{}

// Resolve returns the host's folders. On Windows, only the store needs a known
// folder unless includeLocal is set.
func (Resolver) Resolve(lookup Lookup, assets Assets, includeLocal bool) (Folders, error) {
	return resolve(lookup, assets, includeLocal)
}

// Local returns the folders for local workloads.
func (Resolver) Local(ctx context.Context, lookup Lookup, assets Assets) (Folders, error) {
	return local(ctx, lookup, assets)
}

// HostConfigFiles lists where the host keeps a program family's config files,
// with the least important one first. A file may be missing.
func (Resolver) HostConfigFiles(lookup Lookup, family string) ([]string, error) {
	return hostConfigFiles(lookup, family)
}

// AllowRelativeAssets says if a config file may name a relative folder for the assets.
func (Resolver) AllowRelativeAssets() bool { return allowRelativeAssets }

// PrepareDirectory creates a private directory. Linux and macOS also refuse a
// symbolic link or another user's directory, and set the mode to 0700. Windows gives the
// directory that it creates an access list of its own, and leaves one that's there as it
// is, so whoever relies on the list reads it back with files.CheckPrivate.
func PrepareDirectory(path string) error {
	err := makeDirectory(path)
	if err != nil {
		return fmt.Errorf("create directory: %w", err)
	}

	return secure(path)
}

// CheckSocket refuses a path that is too long for a Unix socket on this system.
func CheckSocket(path string) error {
	if len(path) > socketLimit {
		return fmt.Errorf("socket %q has %d bytes and exceeds the %d-byte limit: %w",
			path, len(path), socketLimit, os.ErrInvalid)
	}

	return nil
}
