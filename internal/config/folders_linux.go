// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package config

import (
	"path/filepath"
	"strings"
)

// Linux and Windows have no secret store yet, so they have no default socket.
const defaultSocket = false

func (f *Folders) platform(lookup func(string) (string, bool), _ bool) error {
	if f.Assets == "" {
		f.Assets = xdg(lookup, "XDG_DATA_HOME", ".local/share", "workloads")
	}

	f.Cache = xdg(lookup, "XDG_CACHE_HOME", ".cache", "")
	f.State = xdg(lookup, "XDG_STATE_HOME", ".local/state", "")
	f.Runtime = xdg(lookup, "XDG_RUNTIME_DIR", "", "")

	// systemd lists multiple directories in declaration order.
	first := func(name, fallback string) string {
		value, _ := lookup(name)
		path, _, _ := strings.Cut(value, ":")

		if !filepath.IsAbs(path) {
			return fallback
		}

		return path
	}

	if state := first("STATE_DIRECTORY", ""); state != "" {
		f.State = state
		if f.Store == "" {
			f.Store = state
		}
	}

	f.Logs = first("LOGS_DIRECTORY", f.State)

	f.Runtime = first("RUNTIME_DIRECTORY", f.Runtime)
	if f.Runtime == "" && f.State != "" {
		f.Runtime = filepath.Join(f.State, "run")
	}

	return nil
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
