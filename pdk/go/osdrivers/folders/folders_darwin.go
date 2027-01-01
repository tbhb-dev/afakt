// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package folders

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// homeVariable names the user's home folder.
const homeVariable = "HOME"

// macOS keeps 104 bytes for a socket's path, with the zero byte at its end.
const socketLimit = 103

// local resolves the folders for local workloads. Their sockets are in the
// user's temporary directory, where a path is short enough for one.
func local(
	ctx context.Context, lookup Lookup, assets Assets,
) (Folders, error) {
	paths, err := workloads(lookup, assets)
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

	return paths, nil
}

// resolve finds the folders below the user's Library. Without an absolute HOME,
// it returns only the ones that don't need it.
func resolve(
	lookup Lookup, assets Assets, _ bool,
) (Folders, error) {
	paths := found(Own(assets))
	paths.platform(lookup, assets.Env)

	return Folders(paths), nil
}

// found has a method that fills in the folders of this system.
type found Folders

func (f *found) platform(lookup Lookup, override string) {
	home, _ := lookup("HOME")
	library := filepath.Join(home, "Library")
	support := filepath.Join(library, "Application Support", "dev.afakt")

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

		// A path that's too long leaves the server without a default socket.
		socket := filepath.Join(f.Runtime, "server.sock")
		if CheckSocket(socket) == nil {
			f.Socket = socket
		}
	}

	if filepath.IsAbs(f.Store) {
		f.Link = filepath.Join(f.Store, "link.sock")
	}

	if f.Assets != "" || !filepath.IsAbs(home) {
		return
	}

	f.Assets = support
	f.State = filepath.Join(f.Assets, "state")
	f.Logs = library + "/Logs/dev.afakt"
}
