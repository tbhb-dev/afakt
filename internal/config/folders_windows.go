// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package config

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var _ error = syscall.Errno(0)

// PlatformSettings holds file keys specific to this operating system.
type PlatformSettings struct {
	Storage *struct {
		Assets string `toml:"assets"`
	} `toml:"storage"`
}

// Folders asks Windows for the machine, roaming and local profile paths.
func (c *Config) Folders(_ func(string) (string, bool)) (Folders, error) {
	return c.windowsFolders(windows.KnownFolderPath)
}

func (c *Config) windowsFolders(known func(*windows.KNOWNFOLDERID, uint32) (string, error)) (Folders, error) {
	system, err := known(windows.FOLDERID_ProgramData, 0)
	if err != nil {
		return Folders{}, fmt.Errorf("resolve ProgramData: %w", err)
	}

	user, err := known(windows.FOLDERID_RoamingAppData, 0)
	if err != nil {
		return Folders{}, fmt.Errorf("resolve RoamingAppData: %w", err)
	}

	local, err := known(windows.FOLDERID_LocalAppData, 0)
	if err != nil {
		return Folders{}, fmt.Errorf("resolve LocalAppData: %w", err)
	}

	root := filepath.Join(local, "afakt")
	assets := root
	if c.Storage != nil && c.Storage.Assets != "" {
		assets = c.Storage.Assets
	}

	return Folders{
		SystemConfig: filepath.Join(system, "afakt", "config.toml"),
		UserConfig:   filepath.Join(user, "afakt", "config.toml"),
		ServiceState: filepath.Join(system, "afakt", "state"),
		ServiceLogs:  filepath.Join(system, "afakt", "logs"),
		Assets:       assets,
		State:        filepath.Join(root, "state"),
		Cache:        filepath.Join(root, "cache"),
		Logs:         filepath.Join(root, "logs"),
	}, nil
}

// CreateUserDirs protects new profile directories at creation time. Leave
// existing folders and any operator-supplied storage location alone.
func (f Folders) CreateUserDirs() error {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return fmt.Errorf("identify profile owner: %w", err)
	}

	sd, err := windows.SecurityDescriptorFromString(
		"D:P(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)(A;OICI;FA;;;" + user.User.Sid.String() + ")")
	if err != nil {
		return fmt.Errorf("build profile permissions: %w", err)
	}

	sa := windows.SecurityAttributes{Length: uint32(unsafe.Sizeof(windows.SecurityAttributes{})), SecurityDescriptor: sd}
	for _, dir := range []string{filepath.Dir(f.UserConfig), filepath.Dir(f.State), f.State, f.Cache, f.Logs} {
		path, err := windows.UTF16PtrFromString(profilePath(dir))
		if err != nil {
			return fmt.Errorf("encode profile path: %w", err)
		}

		err = windows.CreateDirectory(path, &sa)
		if err != nil && !errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
			return fmt.Errorf("create %s: %w", dir, err)
		}
	}

	return nil
}

// CreateDirectory takes extended paths for long local and redirected profiles.
func profilePath(dir string) string {
	switch {
	case strings.HasPrefix(dir, `\\?\`), strings.HasPrefix(dir, `\\.\`):
		return dir
	case strings.HasPrefix(dir, `\\`):
		return `\\?\UNC\` + dir[2:]
	default:
		return `\\?\` + dir
	}
}
