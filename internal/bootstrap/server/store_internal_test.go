// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build linux

package server

import (
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStoreDirectory(t *testing.T) {
	t.Parallel()

	state := t.TempDir()
	requireOK(t, os.Chmod(state, 0o755))

	var warnings strings.Builder

	store, err := openStore(t.Context(), state, slog.New(slog.NewTextHandler(&warnings, nil)))
	requireOK(t, err)
	requireOK(t, store.Close())

	info, err := os.Stat(state)
	if err != nil || info == nil || info.Mode().Perm() != 0o700 ||
		strings.Count(warnings.String(), state) != 1 {
		t.Errorf("expected private state directory, got %v, %v", info, err)
	}

	_, err = os.Stat(filepath.Join(state, "server.db"))
	requireOK(t, err)
}

func TestForeignState(t *testing.T) {
	t.Parallel()

	if os.Geteuid() == 0 {
		t.Skip("root owns /")
	}

	_, err := openStore(t.Context(), "/", slog.Default())
	if err == nil || !strings.Contains(err.Error(), "belongs to another user") {
		t.Fatal(err)
	}
}
