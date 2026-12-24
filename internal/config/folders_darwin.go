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

const (
	defaultSocket = true
	socketLimit   = 103
)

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
	support := filepath.Join(library, "Application Support", "dev.afakt")
	override, _ := lookup("AFAKT_STORAGE_ASSETS")

	// Only the environment override moves the server's database, never a
	// storage.assets from a file.
	if override == "" {
		f.Store = ""
	}

	if filepath.IsAbs(home) {
		// Downloads go to the cache, also with an assets folder of the operator's own.
		f.Cache = library + "/Caches/dev.afakt"
		f.Runtime = filepath.Join(support, "run")

		if override == "" {
			f.Store = f.Runtime
		}
	}

	if filepath.IsAbs(f.Store) {
		f.Link = filepath.Join(f.Store, "link.sock")
	}

	if f.Assets != "" || !filepath.IsAbs(home) {
		return nil
	}

	f.Assets = support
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
