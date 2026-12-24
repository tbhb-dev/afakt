// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package config

import (
	"fmt"
	"math"
	"path/filepath"
	"syscall"

	"golang.org/x/sys/windows"
)

const allowRelativeAssets = true

// Linux and Windows have no secret store yet, so they have no default socket.
const (
	defaultSocket = false
	socketLimit   = math.MaxInt
)

// The errortype analyzer needs this declaration to recognize syscall.Errno.
var _ error = syscall.Errno(0)

func checkDirectory(string) error { return nil }

func (f *Folders) platform(lookup func(string) (string, bool), includeLocal bool) error {
	if override, _ := lookup("AFAKT_STORAGE_ASSETS"); override == "" {
		f.Store = ""
	}

	// Windows services only use an explicitly configured store.
	if !includeLocal {
		return nil
	}

	return f.windowsFolders(windows.KnownFolderPath, true)
}

func (f *Folders) windowsFolders(
	known func(*windows.KNOWNFOLDERID, uint32) (string, error),
	includeLocal bool,
) error {
	system, err := known(windows.FOLDERID_ProgramData, 0)
	if err != nil {
		return fmt.Errorf("resolve ProgramData: %w", err)
	}

	user, err := known(windows.FOLDERID_RoamingAppData, 0)
	if err != nil {
		return fmt.Errorf("resolve RoamingAppData: %w", err)
	}

	if includeLocal {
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
	}

	f.SystemConfig = filepath.Join(system, "afakt", "config.toml")
	f.UserConfig = filepath.Join(user, "afakt", "config.toml")
	f.ServiceState = filepath.Join(system, "afakt", "state")
	f.ServiceLogs = filepath.Join(system, "afakt", "logs")

	return nil
}

func (c *Config) host(_ func(string) (string, bool)) error {
	var paths Folders
	if err := paths.windowsFolders(windows.KnownFolderPath, false); err != nil {
		return err
	}
	return c.readHost(paths)
}

func (c *Config) readHost(paths Folders) error {
	for _, path := range []string{paths.SystemConfig, paths.UserConfig} {
		if err := c.read(path, "host", false); err != nil {
			return err
		}
	}
	return nil
}
