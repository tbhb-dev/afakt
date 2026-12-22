// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build linux

package server

import (
	"os"
	"path/filepath"
	"testing"
)

func TestStoreDirectory(t *testing.T) {
	t.Parallel()

	state := filepath.Join(t.TempDir(), "unit", "state")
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
