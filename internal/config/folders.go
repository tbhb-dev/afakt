// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package config

import (
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
)

const privateMode = 0o700

// Folders separates workload data from history, logs and disposable files.
// An empty path means that no absolute base was available.
type Folders struct {
	Assets, State, Logs, Cache, Runtime string
	Store                               string // Empty keeps the embedded database in memory.
}

// ResolveFolders applies environment overrides to the configured assets path.
func ResolveFolders(lookup func(string) (string, bool), assets string, stderr io.Writer) Folders {
	if override, _ := lookup("AFAKT_VM_ASSETS"); override != "" {
		assets = override
	}

	var folders Folders
	if assets != "" {
		folders.Assets, folders.Store = assets, filepath.Join(assets, "run")
	}

	folders.platform(lookup, stderr)

	return folders
}

// PrivateDir prepares a directory for server state or sockets.
func PrivateDir(path string, logger *slog.Logger) error {
	err := os.MkdirAll(path, privateMode)
	if err != nil {
		return errors.Join(err)
	}

	return secureDir(path, logger)
}

type lookupEnv func(string) (string, bool)

func (lookup lookupEnv) xdg(name, fallback, subdir string) string {
	base, _ := lookup(name)
	if filepath.IsAbs(base) {
		return filepath.Join(base, subdir)
	}

	if home, _ := lookup("HOME"); fallback != "" && filepath.IsAbs(home) {
		return filepath.Join(home, fallback, subdir)
	}

	return ""
}
