// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package server

import (
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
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

	cfg := listenerConfig("127.0.0.1", "")
	cfg.Folders.Store = "relative"

	_, err := lockFolder(t.Context(), slog.New(slog.DiscardHandler), cfg)
	if !errors.Is(err, os.ErrInvalid) {
		t.Errorf("lock of a relative folder: %v", err)
	}

	store, err := openStore(t.Context(), folder)
	requireOK(t, err)
	requireOK(t, store.Close())

	_, err = os.Stat(filepath.Join(folder, "server.db"))
	requireOK(t, err)
}

func TestPermissionWarning(t *testing.T) {
	t.Parallel()

	state := t.TempDir()
	requireOK(t, os.Chmod(state, 0o755)) // #nosec G302 -- Exercise the permission repair.

	info, err := os.Stat(state)
	if err != nil || info.Mode().Perm() != 0o755 {
		t.Skipf("no such permissions here: %v", err)
	}

	cfg := listenerConfig("127.0.0.1", "")
	cfg.Folders.Store = state

	var logged strings.Builder

	// The second start has nothing to change.
	for range 2 {
		lock, err := lockFolder(t.Context(), slog.New(slog.NewJSONHandler(&logged, nil)), cfg)
		requireOK(t, err)

		if lock != nil {
			requireOK(t, lock.Release())
		}
	}

	const want = `"level":"WARN","msg":"changed a folder's permissions","folder":"database",` +
		`"before":"drwxr-xr-x","after":"drwx------"}` + "\n"

	if got := logged.String(); !strings.HasSuffix(got, want) || strings.Count(got, "\n") != 1 {
		t.Errorf("log: %s", got)
	}
}

// A server checks its database file, and the file of its lock only if it has one.
func TestDatabaseFilesWithoutLock(t *testing.T) {
	t.Parallel()

	cfg := listenerConfig("127.0.0.1", "")
	cfg.Folders.Store = stateFolder(t)

	store, err := openStore(t.Context(), cfg.Folders.Store)
	requireOK(t, err)

	defer func() { requireOK(t, store.Close()) }()

	held, err := sqlite.LockServer(filepath.Join(cfg.Folders.Store, "server.db"))
	requireOK(t, err)

	defer func() { requireOK(t, held.Release()) }()

	withLock, err := databaseFiles(nil, cfg, held)
	requireOK(t, err)

	without, err := databaseFiles(nil, cfg, noLock{memoryLock{}})
	requireOK(t, err)

	check := func(place string, wantWith bool) {
		if withLock.Present(t.Context()) != wantWith || !without.Present(t.Context()) {
			t.Errorf("%s: want %t with a lock, and true without", place, wantWith)
		}
	}

	check("all files there", true)
	requireOK(t, os.Remove(filepath.Join(cfg.Folders.Store, "server.db.lock")))
	check("no lock file", false)
}
