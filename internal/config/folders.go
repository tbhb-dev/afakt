// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package config

import (
	"path/filepath"
	"runtime"
	"strings"
)

const linuxOS = "linux"

// Folders separates workload data from history, logs and disposable files.
// An empty path means that no absolute base was available.
type Folders struct {
	Assets, State, Logs, Cache, Runtime string
	Store                               string // Empty keeps the embedded database in memory.
}

func (c *Config) resolveFolders(lookup func(string) (string, bool)) {
	folders := &c.Folders
	if assets, _ := lookup("AFAKT_VM_ASSETS"); assets != "" {
		folders.Assets = assets
	}

	if folders.Assets != "" {
		folders.Store = filepath.Join(folders.Assets, "run")
	}

	if runtime.GOOS != linuxOS {
		return
	}

	home, _ := lookup("HOME")
	xdg := func(name, fallback string) string {
		base, _ := lookup(name)
		if filepath.IsAbs(base) {
			return filepath.Join(base, "afakt")
		}

		if fallback != "" && filepath.IsAbs(home) {
			return filepath.Join(home, fallback, "afakt")
		}

		return ""
	}

	if folders.Assets == "" {
		if data := xdg("XDG_DATA_HOME", ".local/share"); data != "" {
			folders.Assets = filepath.Join(data, "workloads")
		}
	}

	folders.Cache = xdg("XDG_CACHE_HOME", ".cache")
	folders.State = xdg("XDG_STATE_HOME", ".local/state")
	folders.Logs = folders.State
	folders.Runtime = xdg("XDG_RUNTIME_DIR", "")
	folders.serviceDirs(lookup)
}

func (f *Folders) serviceDirs(lookup func(string) (string, bool)) {
	// systemd lists multiple directories in declaration order.
	first := func(name string) string {
		value, _ := lookup(name)
		path, _, _ := strings.Cut(value, ":")

		return path
	}

	if state := first("STATE_DIRECTORY"); filepath.IsAbs(state) {
		f.State = state
		if f.Store == "" {
			f.Store = state
		}
	}

	if logs := first("LOGS_DIRECTORY"); filepath.IsAbs(logs) {
		f.Logs = logs
	}

	if run := first("RUNTIME_DIRECTORY"); filepath.IsAbs(run) {
		f.Runtime = run
	}
}
