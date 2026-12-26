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

	"go.tbhb.dev/afakt/internal/driver/folders"
	"go.tbhb.dev/afakt/internal/support/folder"
)

// Local resolves the folders for local workloads. Their sockets are in the
// user's temporary directory, where a path is short enough for one.
func (r Resolver) Local(
	ctx context.Context, lookup folders.Lookup, assets string,
) (folders.Folders, error) {
	paths, err := folder.Local(r, lookup, assets)
	if err != nil {
		return paths, err //nolint:wrapcheck // It says what failed.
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

// Resolve finds the folders below the user's Library. Without an absolute HOME,
// it returns only the ones that don't need it.
func (Resolver) Resolve(lookup folders.Lookup, assets string, _ bool) (folders.Folders, error) {
	paths := found(folder.Own(lookup, assets))
	paths.platform(lookup)

	return folders.Folders(paths), nil
}

// found has a method that fills in the folders of this system.
type found folders.Folders

func (f *found) platform(lookup folders.Lookup) {
	home, _ := lookup("HOME")
	library := filepath.Join(home, "Library")
	support := filepath.Join(library, "Application Support", "dev.afakt")
	override, _ := lookup(folders.AssetsEnv)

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
		if (Resolver{}).CheckSocket(socket) == nil {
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
