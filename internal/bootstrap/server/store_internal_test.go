// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package server

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"go.tbhb.dev/afakt/internal/adapter/outbound/store/sqlite"
)

var _ error = syscall.Errno(0) // Tells errortype how syscall uses it.

func TestStoreFolder(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	file, folder := filepath.Join(root, "file"), filepath.Join(root, "new", "state")
	requireOK(t, os.WriteFile(file, nil, 0o600))

	for state, want := range map[string]error{"relative": os.ErrInvalid, file: syscall.ENOTDIR} {
		_, err := openStore(t.Context(), state)
		if !errors.Is(err, want) {
			t.Errorf("open %q: %v, want %v", state, err, want)
		}
	}

	store, err := openStore(t.Context(), folder)
	requireOK(t, err)
	requireOK(t, store.Close())

	_, err = os.Stat(filepath.Join(folder, "server.db"))
	requireOK(t, err)
}

func TestDatabaseFiles(t *testing.T) {
	t.Parallel()

	for _, lost := range []string{"server.db", "server.db.lock"} {
		cfg := listenerConfig("127.0.0.1", "")
		cfg.Folders.Store = stateFolder(t)

		folder := sqlite.Folder{State: cfg.Folders.Store, Log: nil}

		held, lockFile, err := folder.Acquire(t.Context())
		if err != nil || held == nil {
			t.Fatalf("lock %v, %v", held, err)

			return
		}

		store, err := openStore(t.Context(), cfg.Folders.Store)
		requireOK(t, err)

		files, err := databaseFiles(nil, cfg, lockFile)
		if err != nil || files == nil {
			t.Fatalf("files %v, %v", files, err)

			return
		}

		before := files.Present(t.Context())
		requireOK(t, os.Remove(filepath.Join(cfg.Folders.Store, lost)))

		if after := files.Present(t.Context()); !before || after {
			t.Errorf("with all files %t, without %s %t: want true and false", before, lost, after)
		}

		requireOK(t, errors.Join(store.Close(), held.Release()))
	}
}
