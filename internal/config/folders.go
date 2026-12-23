// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package config

import (
	"fmt"
	"os"
	"path/filepath"
)

// Folders separates workload data from history, logs and disposable files.
// An empty path means that no absolute base was available.
type Folders struct {
	Assets, State, Logs, Cache, Runtime string
	Store                               string // Empty keeps the embedded database in memory.
	RuntimeFallback                     bool
}

// ResolveFolders applies environment overrides to the configured assets path.
func ResolveFolders(lookup func(string) (string, bool), assets string) Folders {
	var folders Folders

	if override, _ := lookup("AFAKT_VM_ASSETS"); override != "" {
		assets = override
	}

	if assets != "" {
		folders.Assets, folders.Store = assets, filepath.Join(assets, "run")
	}

	folders.platform(lookup)

	return folders
}

// DefaultAssets is the workloads folder that applies when no setting chooses one.
func DefaultAssets(lookup func(string) (string, bool)) string {
	var folders Folders

	folders.platform(lookup)

	return folders.Assets
}

const privateMode = 0o700

// PrepareDirectory creates a private directory and checks existing Linux directories.
func PrepareDirectory(path string) error {
	err := os.MkdirAll(path, privateMode)
	if err != nil {
		return fmt.Errorf("create directory: %w", err)
	}

	return checkDirectory(path)
}

func xdg(lookup func(string) (string, bool), name, fallback, child string) string {
	home, _ := lookup("HOME")

	base, _ := lookup(name)
	if filepath.IsAbs(base) {
		return filepath.Join(base, "afakt", child)
	}

	if fallback != "" && filepath.IsAbs(home) {
		return filepath.Join(home, fallback, "afakt", child)
	}

	return ""
}
