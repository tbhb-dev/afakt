// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package config

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// PlatformSettings holds file keys specific to macOS.
type PlatformSettings struct {
	Storage *struct {
		Assets string `toml:"assets"`
	} `toml:"storage"`
}

// LocalFolders loads workload settings without applying server flags or addresses.
func LocalFolders(ctx context.Context, lookup func(string) (string, bool)) (Folders, error) {
	var cfg Config

	if assets, _ := lookup("AFAKT_VM_ASSETS"); assets == "" {
		skip, err := skipUserConfig(nil, lookup)
		if err != nil {
			return Folders{}, err
		}

		path, _ := lookup(configEnv)

		err = cfg.files(path, skip, func() (Folders, error) { return cfg.folders(ctx, lookup) })
		if err != nil {
			return Folders{}, err
		}
	}

	return cfg.folders(ctx, lookup)
}

// Folders resolves the Library directories and the user's socket directory.
func (c *Config) Folders(lookup func(string) (string, bool)) (Folders, error) {
	return c.folders(context.Background(), lookup)
}

func (c *Config) folders(ctx context.Context, lookup func(string) (string, bool)) (Folders, error) {
	var paths Folders

	// getconf calls confstr even when the shell overrides TMPDIR.
	temp, err := exec.CommandContext(ctx, "/usr/bin/getconf", "DARWIN_USER_TEMP_DIR").Output()
	if err != nil {
		return paths, fmt.Errorf("get user temporary directory: %w", err)
	}

	paths.Runtime = filepath.Join(strings.TrimSuffix(string(temp), "\n"), "afakt")
	if !filepath.IsAbs(paths.Runtime) {
		return paths, fmt.Errorf("no absolute user temporary directory: %w", os.ErrInvalid)
	}

	paths.SystemConfig = "/Library/Application Support/dev.afakt/config.toml"
	home, _ := lookup("HOME")
	library := filepath.Join(home, "Library")
	support := filepath.Join(library, "Application Support", "dev.afakt")

	if filepath.IsAbs(home) {
		paths.UserConfig = filepath.Join(support, "config.toml")
	}

	assets, _ := lookup("AFAKT_VM_ASSETS")
	if assets == "" && c.Storage != nil {
		assets = c.Storage.Assets
	}

	if assets != "" {
		paths.Assets, err = filepath.Abs(assets)
		paths.State = filepath.Join(paths.Assets, "local")

		return paths, errors.Join(err)
	}

	if paths.UserConfig == "" {
		return paths, fmt.Errorf("no absolute HOME: %w", os.ErrInvalid)
	}

	paths.Assets = filepath.Join(support, "workloads")
	paths.State = filepath.Join(support, "state")
	paths.Logs = filepath.Join(library, "Logs", "dev.afakt")
	paths.Cache = filepath.Join(library, "Caches", "dev.afakt")

	return paths, nil
}
