// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package config

import (
	"fmt"
	"path/filepath"

	"golang.org/x/sys/windows"
)

func folder(id *windows.KNOWNFOLDERID) (string, error) {
	root, err := windows.KnownFolderPath(id, 0)
	if err != nil {
		return "", fmt.Errorf("resolve Windows known folder %v: %w", id, err)
	}

	return filepath.Join(root, "afakt"), nil
}

// ServiceFolders holds the machine-wide configuration and service directories.
type ServiceFolders struct {
	Config, State, Logs string
}

// WindowsServiceFolders locates files shared across logins.
func WindowsServiceFolders() (ServiceFolders, error) {
	root, err := folder(windows.FOLDERID_ProgramData)
	if err != nil {
		return ServiceFolders{}, err
	}

	return ServiceFolders{
		Config: filepath.Join(root, "config.toml"),
		State:  filepath.Join(root, "state"),
		Logs:   filepath.Join(root, "logs"),
	}, nil
}

// PlatformSettings holds file keys specific to this operating system.
type PlatformSettings struct {
	Storage *struct {
		Assets string `toml:"assets"`
	} `toml:"storage"`
}

// LocalFolders keeps workload data and disposable files outside the roaming profile.
type LocalFolders struct {
	Assets, State, Cache, Logs string
}

// WindowsLocalFolders uses the storage.assets setting when supplied.
func (c *Config) WindowsLocalFolders() (LocalFolders, error) {
	root, err := folder(windows.FOLDERID_LocalAppData)
	if err != nil {
		return LocalFolders{}, err
	}

	assets := root
	if c.Storage != nil && c.Storage.Assets != "" {
		assets = c.Storage.Assets
	}

	return LocalFolders{
		Assets: assets,
		State:  filepath.Join(root, "state"),
		Cache:  filepath.Join(root, "cache"),
		Logs:   filepath.Join(root, "logs"),
	}, nil
}

func (c *Config) host(_ func(string) (string, bool)) error {
	return readWindowsHost(c.read)
}

func readWindowsHost(read func(string, string, bool) error) error {
	service, err := WindowsServiceFolders()
	if err != nil {
		return err
	}

	err = read(service.Config, "host", false)
	if err != nil {
		return err
	}

	user, err := folder(windows.FOLDERID_RoamingAppData)
	if err != nil {
		return err
	}

	return read(filepath.Join(user, "config.toml"), "host", false)
}
