// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package config

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

const linuxFolders = true

func (f *Folders) platform(lookup lookupEnv, stderr io.Writer) {
	if f.Assets == "" {
		f.Assets = lookup.xdg("XDG_DATA_HOME", ".local/share", "afakt/workloads")
	}

	f.Cache = lookup.xdg("XDG_CACHE_HOME", ".cache", "afakt")
	f.State = lookup.xdg("XDG_STATE_HOME", ".local/state", "afakt")
	f.Runtime = lookup.xdg("XDG_RUNTIME_DIR", "", "afakt")
	f.serviceDirs(lookup)

	if f.Runtime == "" && f.State != "" {
		f.Runtime = filepath.Join(f.State, "run")
		logger := slog.New(slog.NewJSONHandler(stderr, nil))
		logger.Warn("no absolute XDG_RUNTIME_DIR, using fallback", "path", f.Runtime)
	}
}

func (f *Folders) serviceDirs(lookup lookupEnv) {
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

	f.Logs = f.State
	if logs := first("LOGS_DIRECTORY"); filepath.IsAbs(logs) {
		f.Logs = logs
	}

	if run := first("RUNTIME_DIRECTORY"); filepath.IsAbs(run) {
		f.Runtime = run
	}
}

// SocketPath prepares the runtime directory for a workload socket.
func (f *Folders) SocketPath(name string, logger *slog.Logger) (string, error) {
	if f.Runtime == "" || !filepath.IsLocal(name) {
		return "", fmt.Errorf("missing runtime folder or invalid socket name: %w", os.ErrInvalid)
	}

	path := filepath.Join(f.Runtime, name)

	err := checkSocket(path)
	if err != nil {
		return "", err
	}

	if f.Runtime == filepath.Join(f.State, "run") {
		err = PrivateDir(f.State, logger)
		if err != nil {
			return "", err
		}
	}

	return path, PrivateDir(f.Runtime, logger)
}

func checkSocket(path string) error {
	const limit = 107
	if len(path) > limit {
		return fmt.Errorf("%w: socket %q exceeds the Linux limit of %d bytes", ErrBind, path, limit)
	}

	return nil
}

func secureDir(path string, logger *slog.Logger) error {
	// #nosec G304 -- Open the configured directory itself without following a final symlink.
	dir, err := os.OpenFile(path, os.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return errors.Join(err)
	}
	defer func() { _ = dir.Close() }()

	info, err := dir.Stat()
	if err != nil {
		return errors.Join(err)
	}

	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || int(stat.Uid) != os.Geteuid() {
		return fmt.Errorf("directory %q belongs to another user: %w", path, os.ErrPermission)
	}

	if info.Mode().Perm() != privateMode {
		err = dir.Chmod(privateMode)
		if err != nil {
			return errors.Join(err)
		}

		logger.Warn("changed directory permissions to 0700", "path", path)
	}

	return nil
}
