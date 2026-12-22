// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider //nolint:testpackage // Share the cached archive fixture.

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"go.tbhb.dev/afakt/internal/domain/workload"
)

// A corrupted cached archive fails the launch before the supervisor, and so any
// guest, starts.
//
//nolint:paralleltest // Sets PATH for the fake registry client.
func TestCorruptCacheStopsLaunch(t *testing.T) {
	dir, _ := cachedArchiveFixture(t)
	corruptCache(t, dir)

	started := filepath.Join(dir, "started")
	binary := filepath.Join(dir, "supervisor")

	//nolint:gosec // A stand-in supervisor in the test directory.
	err := os.WriteFile(binary, []byte("#!/bin/sh\ntouch '"+started+"'\n"), 0o700)
	if err != nil {
		t.Fatal(err)
	}

	provider := Provider{
		Binary: binary,
		Assets: filepath.Join(dir, "assets"),
		State:  filepath.Join(dir, "run"),
	}

	var spec workload.WorkloadSpec

	spec.ImageRef = "fixture"

	guest, err := provider.Launch(t.Context(), spec)
	if guest != nil || err == nil {
		t.Fatalf("launched from a corrupted archive: %v", err)
	}

	_, err = os.Stat(started)
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("supervisor started: %v", err)
	}

	entries, err := os.ReadDir(provider.State)
	if err != nil || len(entries) != 0 {
		t.Fatalf("leftover state: %v, %v", entries, err)
	}
}
