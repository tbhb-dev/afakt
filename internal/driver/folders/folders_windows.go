// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package folders

import (
	"context"
	"fmt"
	"path/filepath"
	"syscall"

	"golang.org/x/sys/windows"
)

// The errortype analyzer needs this declaration to recognize syscall.Errno.
var _ error = syscall.Errno(0)

// Windows keeps 108 bytes for a socket's path, with the zero byte at its end.
const socketLimit = 107

// local resolves the folders for local workloads.
func local(
	_ context.Context, lookup Lookup, assets Assets,
) (Folders, error) {
	return workloads(lookup, assets)
}

// resolve asks Windows for its folders if includeLocal is set. Windows has no
// secret store yet, so the server has no default socket.
func resolve(
	_ Lookup, assets Assets, includeLocal bool,
) (Folders, error) {
	paths := found(Own(assets))
	err := paths.platform(assets.Env, includeLocal)

	return Folders(paths), err
}

// found has methods that fill in the folders of this system.
type found Folders

func (f *found) platform(override string, includeLocal bool) error {
	if override == "" {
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
