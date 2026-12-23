// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package config

import (
	"fmt"
	"path/filepath"
	"syscall"

	"golang.org/x/sys/windows"
)

var _ error = syscall.Errno(0)

func (f *Folders) platform(lookup func(string) (string, bool)) error {
	if override, _ := lookup("AFAKT_VM_ASSETS"); override == "" {
		f.Store = ""
	}

	return f.windowsFolders(windows.KnownFolderPath)
}

func (f *Folders) windowsFolders(known func(*windows.KNOWNFOLDERID, uint32) (string, error)) error {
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
	f.SystemConfig = filepath.Join(system, "afakt", "config.toml")
	f.UserConfig = filepath.Join(user, "afakt", "config.toml")
	f.ServiceState = filepath.Join(system, "afakt", "state")
	f.ServiceLogs = filepath.Join(system, "afakt", "logs")
	f.State = filepath.Join(root, "state")
	f.Cache = filepath.Join(root, "cache")
	f.Logs = filepath.Join(root, "logs")

	return nil
}

func (c *Config) host(_ func(string) (string, bool)) error {
	var paths Folders
	if err := paths.windowsFolders(windows.KnownFolderPath); err != nil {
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
