// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package folders

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"go.tbhb.dev/afakt/internal/driver/folders"
)

// Local resolves the folders for local workloads. It's an error if one of them
// has no absolute base.
func (r Resolver) Local(
	_ context.Context, lookup folders.Lookup, assets folders.Assets,
) (folders.Folders, error) {
	paths, err := folders.Local(r, lookup, assets)
	if err != nil {
		return paths, fmt.Errorf("resolve local folders: %w", err)
	}

	state, _ := r.Resolve(lookup, folders.Assets{File: "", Env: ""}, true)

	switch {
	case filepath.IsAbs(assets.Env):
		paths.Link = filepath.Join(assets.Env, "run", "link.sock")
	case assets.Env == "" && filepath.IsAbs(state.State):
		paths.Link = filepath.Join(state.State, "link.sock")
	}

	if assets.Env == "" && assets.File == "" && paths.Assets != "" {
		paths.State = filepath.Join(filepath.Dir(paths.Assets), "local")
	}

	needed := []string{paths.Assets, paths.State, paths.Cache, paths.Runtime}
	if slices.Contains(needed, "") {
		err = fmt.Errorf("no absolute HOME: %w", os.ErrInvalid)
	}

	return paths, err
}

// Resolve follows the XDG variables, and the ones that systemd gives a service.
// Linux has no secret store yet, so the server has no default socket.
func (Resolver) Resolve(
	lookup folders.Lookup, assets folders.Assets, _ bool,
) (folders.Folders, error) {
	paths := found(folders.Own(assets))
	paths.platform(lookup)

	return folders.Folders(paths), nil
}

// found has a method that fills in the folders of this system.
type found folders.Folders

func (f *found) platform(lookup folders.Lookup) {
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
}

func xdg(lookup folders.Lookup, name, fallback, child string) string {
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
