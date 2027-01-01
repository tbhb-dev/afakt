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

// homeVariable names the user's home folder.
const homeVariable = "USERPROFILE"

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

// Windows has no secret store yet, so the server has no default socket.
func resolve(
	_ Lookup, assets Assets, includeLocal bool,
) (Folders, error) {
	paths := found(Own(assets))

	// Only the environment moves the server's database.
	if assets.Env == "" {
		paths.Store = ""
	}

	err := paths.windowsFolders(windows.KnownFolderPath, includeLocal)

	return Folders(paths), err
}

type found Folders

func (f *found) windowsFolders(
	known func(*windows.KNOWNFOLDERID, uint32) (string, error), includeLocal bool,
) error {
	if !includeLocal && f.Store != "" {
		return nil
	}

	local, err := known(windows.FOLDERID_LocalAppData, 0)
	if err != nil {
		// A service can lack a user profile. Only the built-in database
		// requires a store, and its opener reports the missing folder.
		if !includeLocal {
			return nil
		}

		return fmt.Errorf("resolve LocalAppData: %w", err)
	}

	root := filepath.Join(local, "afakt")
	if f.Store == "" {
		f.Store = filepath.Join(root, "server")
	}

	if !includeLocal {
		return nil
	}

	system, err := known(windows.FOLDERID_ProgramData, 0)
	if err != nil {
		return fmt.Errorf("resolve ProgramData: %w", err)
	}

	user, err := known(windows.FOLDERID_RoamingAppData, 0)
	if err != nil {
		return fmt.Errorf("resolve RoamingAppData: %w", err)
	}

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
