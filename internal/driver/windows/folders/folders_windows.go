// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package folders

import (
	"context"
	"fmt"
	"path/filepath"
	"syscall"

	"golang.org/x/sys/windows"

	"go.tbhb.dev/afakt/internal/driver/folders"
	"go.tbhb.dev/afakt/internal/support/folder"
)

// The errortype analyzer needs this declaration to recognize syscall.Errno.
var _ error = syscall.Errno(0)

// Local resolves the folders for local workloads.
func (r Resolver) Local(
	_ context.Context, lookup folders.Lookup, assets string,
) (folders.Folders, error) {
	return folder.Local(r, lookup, assets) //nolint:wrapcheck // It says what failed.
}

// Resolve asks Windows for its folders if includeLocal is set. Windows has no
// secret store yet, so the server has no default socket.
func (Resolver) Resolve(
	lookup folders.Lookup, assets string, includeLocal bool,
) (folders.Folders, error) {
	paths := found(folder.Own(lookup, assets))
	err := paths.platform(lookup, includeLocal)

	return folders.Folders(paths), err
}

// found has methods that fill in the folders of this system.
type found folders.Folders

func (f *found) platform(lookup folders.Lookup, includeLocal bool) error {
	if override, _ := lookup(folders.AssetsEnv); override == "" {
		f.Store = ""
	}

	// Windows services only use an explicitly configured store.
	if !includeLocal {
		return nil
	}

	return f.windowsFolders(windows.KnownFolderPath)
}

func (f *found) windowsFolders(
	known func(*windows.KNOWNFOLDERID, uint32) (string, error),
) error {
	system, err := known(windows.FOLDERID_ProgramData, 0)
	if err != nil {
		return fmt.Errorf("resolve ProgramData: %w", err)
	}

	user, err := known(windows.FOLDERID_RoamingAppData, 0)
	if err != nil {
		return fmt.Errorf("resolve RoamingAppData: %w", err)
	}

	local, err := known(windows.FOLDERID_LocalAppData, 0)
	if err != nil {
		return fmt.Errorf("resolve LocalAppData: %w", err)
	}

	root := filepath.Join(local, "afakt")
	if f.Assets == "" {
		f.Assets = root
	}
	f.State = filepath.Join(root, "state")
	f.Cache = filepath.Join(root, "cache")
	f.Logs = filepath.Join(root, "logs")

	f.SystemConfig = filepath.Join(system, "afakt", "config.toml")
	f.UserConfig = filepath.Join(user, "afakt", "config.toml")
	f.ServiceState = filepath.Join(system, "afakt", "state")
	f.ServiceLogs = filepath.Join(system, "afakt", "logs")

	return nil
}
