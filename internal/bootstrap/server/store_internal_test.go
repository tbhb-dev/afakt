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
)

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
