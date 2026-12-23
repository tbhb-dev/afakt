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

const allowRelativeAssets = true

// LocalFolders loads workload settings without applying server flags or addresses.
func LocalFolders(ctx context.Context, lookup func(string) (string, bool)) (Folders, error) {
	var cfg Config

	if assets, _ := lookup("AFAKT_STORAGE_ASSETS"); assets == "" {
		skip, err := skipUserConfig(nil, lookup)
		if err != nil {
			return Folders{}, err
		}

		err = cfg.files(lookup, skip)
		if err != nil {
			return Folders{}, err
		}
	}

	paths, err := ResolveFolders(lookup, cfg.Folders.Assets)
	if err != nil {
		return paths, err
	}

	home, _ := lookup("HOME")
	if !filepath.IsAbs(home) {
		return paths, fmt.Errorf("no absolute HOME: %w", os.ErrInvalid)
	}

	// getconf calls confstr even when the shell overrides TMPDIR.
	temp, err := exec.CommandContext(ctx, "/usr/bin/getconf", "DARWIN_USER_TEMP_DIR").Output()
	if err != nil {
		return paths, fmt.Errorf("get user temporary directory: %w", err)
	}

	paths.Runtime = filepath.Join(strings.TrimSuffix(string(temp), "\n"), "afakt")
	if !filepath.IsAbs(paths.Runtime) {
		return paths, fmt.Errorf("no absolute user temporary directory: %w", os.ErrInvalid)
	}

	if paths.State == "" {
		paths.Assets, err = filepath.Abs(paths.Assets)
		paths.State = filepath.Join(paths.Assets, "local")

		return paths, errors.Join(err)
	}

	return paths, nil
}

func (f *Folders) platform(lookup func(string) (string, bool), _ bool) error {
	home, _ := lookup("HOME")
	library := filepath.Join(home, "Library")

	// Downloads go to the cache, also with an assets folder of the operator's own.
	if filepath.IsAbs(home) {
		f.Cache = library + "/Caches/dev.afakt"
	}

	if f.Assets != "" {
		// Only the environment override enables the server's disk store on macOS.
		if assets, _ := lookup("AFAKT_STORAGE_ASSETS"); assets == "" {
			f.Store = ""
		}

		return nil
	}

	if !filepath.IsAbs(home) {
		return nil
	}

	f.Assets = filepath.Join(library, "Application Support", "dev.afakt")
	f.State = filepath.Join(f.Assets, "state")
	f.Logs = library + "/Logs/dev.afakt"

	return nil
}

func (c *Config) host(lookup func(string) (string, bool)) error {
	home, _ := lookup("HOME")
	if !filepath.IsAbs(home) {
		return fmt.Errorf("no absolute HOME: %w", os.ErrInvalid)
	}

	const file = "Library/Application Support/dev.afakt/config.toml"

	err := c.read("/"+file, "host", false)
	if err != nil {
		return err
	}

	return c.read(filepath.Join(home, file), "host", false)
}
