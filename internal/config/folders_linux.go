// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
)

const linuxFolders = true

func (f *Folders) platform(lookup func(string) (string, bool)) {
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
}

func checkDirectory(path string) error {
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
		return fmt.Errorf("directory %q must belong to the current user: %w", path, os.ErrPermission)
	}
	if info.Mode().Perm() != privateMode {
		if err := dir.Chmod(privateMode); err != nil {
			return fmt.Errorf("secure directory: %w", err)
		}
		fmt.Fprintf(os.Stderr, "afakt: changed permissions on %q to 0700\n", path)
	}
	return nil
}

var warnRuntime sync.Once

// SocketPath prepares the runtime directory when a workload needs a socket.
func (f Folders) SocketPath(name string) (string, error) {
	if f.Runtime == "" || !filepath.IsLocal(name) {
		return "", fmt.Errorf("socket directory or name: %w", os.ErrInvalid)
	}
	path := filepath.Join(f.Runtime, name)
	if err := checkSocket(path); err != nil {
		return "", err
	}
	if f.RuntimeFallback {
		if err := PrepareDirectory(f.State); err != nil {
			return "", err
		}
		warnRuntime.Do(func() {
			fmt.Fprintf(os.Stderr, "afakt: no absolute XDG_RUNTIME_DIR, using %q for sockets\n", f.Runtime)
		})
	}
	if err := PrepareDirectory(f.Runtime); err != nil {
		return "", err
	}
	return path, nil
}

func checkSocket(path string) error {
	const limit = 107
	if len(path) > limit {
		return fmt.Errorf("Linux socket path %q exceeds %d bytes: %w", path, limit, os.ErrInvalid)
	}
	return nil
}
