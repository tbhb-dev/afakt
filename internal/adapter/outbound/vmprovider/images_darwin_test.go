// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider //nolint:testpackage // Share the cached archive fixture.

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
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

	spec.ImageRef = fixtureImage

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

// A failed fetch leaves a managed workload free to launch again: it has no disk
// yet.
//
//nolint:paralleltest // Sets PATH for the fake registry client.
func TestCorruptCacheManagedRetry(t *testing.T) {
	dir, _ := cachedArchiveFixture(t)
	corruptCache(t, dir)

	started := filepath.Join(dir, "started")
	provider := standInProvider(t, dir, "test -f boot/image && touch '"+started+"'")

	var spec workload.WorkloadSpec

	spec.ImageRef = fixtureImage
	spec.Labels = map[string]string{"afakt.workload": t.Name()}
	spec.Owner = workload.Owner{WorkloadID: t.Name(), Generation: 1}

	guest, err := provider.Launch(t.Context(), spec)
	if guest != nil || err == nil || !strings.Contains(err.Error(), "failed verification") {
		t.Fatalf("launched from a corrupted archive: %v", err)
	}

	for _, name := range []string{"managed", bootDir + "*"} {
		found, err := filepath.Glob(filepath.Join(provider.State, "*", name))
		if err != nil || len(found) != 0 {
			t.Fatalf("failed launch left %s: %v, %v", name, found, err)
		}
	}

	// The stand-in exits at once, so the launch stops after it starts.
	_, err = provider.Launch(t.Context(), spec)
	if !errors.Is(err, workload.ErrStopped) {
		t.Fatalf("retry: %v", err)
	}

	_, err = os.Stat(started)
	if err != nil {
		t.Fatalf("retry started no supervisor with images: %v", err)
	}
}

func TestSupervisorEnvironment(t *testing.T) {
	dir, _ := cachedArchiveFixture(t)
	seen := filepath.Join(dir, "environment")
	provider := standInProvider(t, dir, "/usr/bin/env >'"+seen+"'")

	t.Setenv("GITHUB_TOKEN", "registry-secret")
	t.Setenv("HOME", dir)

	var spec workload.WorkloadSpec

	spec.ImageRef = fixtureImage

	_, err := provider.Launch(t.Context(), spec)
	if !errors.Is(err, workload.ErrStopped) {
		t.Fatalf("launch: %v", err)
	}

	//nolint:gosec // Inside the test directory.
	data, err := os.ReadFile(seen)
	if err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(string(data), "HOME="+dir+"\n") {
		t.Fatalf("supervisor lacks HOME:\n%s", data)
	}

	// The shell that stands in for the supervisor adds the last three itself.
	allowed := []string{"HOME", "TMPDIR", "PWD", "SHLVL", "_"}

	for line := range strings.Lines(string(data)) {
		name, _, _ := strings.Cut(line, "=")
		if !slices.Contains(allowed, name) {
			t.Errorf("supervisor inherited %s", name)
		}
	}
}

// standInProvider replaces the supervisor with a shell script.
func standInProvider(t *testing.T, dir, script string) Provider {
	t.Helper()

	binary := filepath.Join(dir, "supervisor")

	//nolint:gosec // A stand-in supervisor in the test directory.
	err := os.WriteFile(binary, []byte("#!/bin/sh\n"+script+"\n"), 0o700)
	if err != nil {
		t.Fatal(err)
	}

	return Provider{
		Binary: binary,
		Assets: filepath.Join(dir, "assets"),
		State:  filepath.Join(dir, "run"),
	}
}
