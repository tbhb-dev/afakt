// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package config

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
)

const allowRelativeAssets = false

const linuxFolders = true

// LocalFolders returns the user's folders without loading service settings.
func LocalFolders(_ context.Context, lookup func(string) (string, bool)) (Folders, error) {
	return ResolveFolders(lookup, "")
}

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
		f.RuntimeFallback = true
		f.Runtime = filepath.Join(f.State, "run")
	}

	return nil
}

func checkDirectory(path string) error {
	// #nosec G304 -- Open only the configured directory and reject final symlinks.
	dir, err := os.OpenFile(path, os.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return fmt.Errorf("open directory: %w", err)
	}
	defer func() { _ = dir.Close() }()

	info, err := dir.Stat()
	if err != nil {
		return fmt.Errorf("inspect directory: %w", err)
	}

	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || int(stat.Uid) != os.Geteuid() {
		return fmt.Errorf("%q must belong to the current user: %w", path, os.ErrPermission)
	}

	if info.Mode().Perm() != privateMode {
		err = dir.Chmod(privateMode)
		if err != nil {
			return fmt.Errorf("secure directory: %w", err)
		}

		fmt.Fprintf(os.Stderr, "afakt: changed permissions on %q to 0700\n", path)
	}

	return nil
}

var warnRuntime sync.Once //nolint:gochecknoglobals // Warn once per process, across all sockets.

// SocketPath prepares the runtime directory when a workload needs a socket.
func (f *Folders) SocketPath(name string) (string, error) {
	if f.Runtime == "" || !filepath.IsLocal(name) {
		return "", fmt.Errorf("socket directory or name: %w", os.ErrInvalid)
	}

	path := filepath.Join(f.Runtime, name)

	err := checkSocket(path)
	if err != nil {
		return "", err
	}

	if f.RuntimeFallback {
		err = PrepareDirectory(f.State)
		if err != nil {
			return "", err
		}

		warnRuntime.Do(func() {
			fmt.Fprintf(os.Stderr, "afakt: no XDG_RUNTIME_DIR, using %q\n", f.Runtime)
		})
	}

	err = PrepareDirectory(f.Runtime)
	if err != nil {
		return "", err
	}

	return path, nil
}

func checkSocket(path string) error {
	const limit = 107
	if len(path) > limit {
		return fmt.Errorf("socket %q exceeds %d bytes: %w", path, limit, os.ErrInvalid)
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

func (c *Config) host(lookup func(string) (string, bool)) error {
	dirs, _ := lookup("XDG_CONFIG_DIRS")
	for _, system := range systemDirs(dirs) {
		err := c.read(filepath.Join(system, "afakt", "config.toml"), "host", false)
		if err != nil {
			return err
		}
	}

	user, _ := lookup("XDG_CONFIG_HOME")
	if !filepath.IsAbs(user) {
		home, _ := lookup("HOME")
		user = filepath.Join(home, ".config")
	}

	if filepath.IsAbs(user) {
		err := c.read(filepath.Join(user, "afakt", "config.toml"), "host", false)
		if err != nil {
			return err
		}
	}

	return nil
}

// systemDirs returns the least important file first so later reads win.
func systemDirs(raw string) []string {
	var dirs []string

	for dir := range strings.SplitSeq(raw, ":") {
		if filepath.IsAbs(dir) {
			dirs = append(dirs, dir)
		}
	}

	if len(dirs) == 0 {
		return []string{"/etc/xdg"}
	}

	slices.Reverse(dirs)

	return dirs
}
