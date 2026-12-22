// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build linux

package server

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStoreDirectory(t *testing.T) {
	t.Parallel()

	state := t.TempDir()
	requireOK(t, os.Chmod(state, 0o755)) // #nosec G302 -- Exercise the permission repair.
	store, err := openStore(t.Context(), state)
	requireOK(t, err)
	requireOK(t, store.Close())

	info, err := os.Stat(state)
	if err != nil || info == nil || info.Mode().Perm() != 0o700 {
		t.Errorf("expected private state directory, got %v, %v", info, err)
	}

	_, err = os.Stat(filepath.Join(state, "server.db"))
	requireOK(t, err)
}

func TestForeignStoreDirectory(t *testing.T) {
	t.Parallel()

	if os.Geteuid() == 0 {
		t.Skip("root owns /proc")
	}

	_, err := openStore(t.Context(), "/proc")
	if err == nil || !strings.Contains(err.Error(), "/proc") ||
		!strings.Contains(err.Error(), "current user") {
		t.Errorf("foreign directory: %v", err)
	}
}
