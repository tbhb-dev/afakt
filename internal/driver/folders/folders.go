// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package folders finds and creates afakt's folders on the system that a program is
// built for.
package folders

import (
	"context"
	"fmt"
	"log/slog"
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

// HostConfigFiles lists where the host keeps config files, with the least important
// one first. A file may be missing.
func (Resolver) HostConfigFiles(lookup Lookup) ([]string, error) { return hostConfigFiles(lookup) }

// AllowRelativeAssets says if a config file may name a relative folder for the assets.
func (Resolver) AllowRelativeAssets() bool { return allowRelativeAssets }

// PrepareDirectory creates a private directory. Linux and macOS also refuse a
// symbolic link or another user's directory, and set the mode to 0700.
func PrepareDirectory(path string) error {
	err := os.MkdirAll(path, privateMode)
	if err != nil {
		return fmt.Errorf("create directory: %w", err)
	}

	return secure(path)
}

// PrepareAndWarn does what [PrepareDirectory] does, and warns when that changed the
// permissions of a directory that was there. The warning names the directory by its use,
// because logs don't contain paths.
func PrepareAndWarn(ctx context.Context, log *slog.Logger, path, use string) error {
	before, _ := os.Lstat(path)

	err := PrepareDirectory(path)
	if err != nil {
		return err
	}

	after, _ := os.Lstat(path)
	if before != nil && after != nil && before.Mode() != after.Mode() {
		log.WarnContext(ctx, "changed a folder's permissions", "folder", use,
			"before", before.Mode().String(), "after", after.Mode().String())
	}

	return nil
}

// CheckSocket refuses a path that is too long for a Unix socket on this system.
func CheckSocket(path string) error {
	if len(path) > socketLimit {
		return fmt.Errorf("socket %q has %d bytes and exceeds the %d-byte limit: %w",
			path, len(path), socketLimit, os.ErrInvalid)
	}

	return nil
}
