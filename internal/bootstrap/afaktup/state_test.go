// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktup

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/app/update"
	fileshost "go.tbhb.dev/afakt/internal/driver/files/host"
)

func TestLoadRecord(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := filepath.Join(dir, "last-run.json")
	state := stateFile{path}
	var empty update.Record
	for _, unreadable := range []stateFile{state, {dir}} {
		if got := unreadable.Load(); got != empty {
			t.Fatalf("load %s: %+v", unreadable.path, got)
		}
	}

	for input, failures := range map[string]int{
		"{": 0, "[]": 0, `"x"`: 0, "null": 0,
		`{"failures":-1}`:                   0,
		`{"failures":2,"extra":{"x":true}}`: 2,
	} {
		if err := os.WriteFile(path, []byte(input), 0o600); err != nil {
			t.Fatal(err)
		}

		var want update.Record
		want.Failures = failures
		if got := state.Load(); got != want {
			t.Errorf("load %q: %+v, want %+v", input, got, want)
		}
	}
}

func TestSaveRecord(t *testing.T) {
	t.Parallel()

	dir := filepath.Join(t.TempDir(), "state")
	path := filepath.Join(dir, "last-run.json")
	state := stateFile{path}
	now := time.Now().UTC().Round(0)

	// No directory is created when JSON encoding fails.
	var invalid update.Record
	invalid.LastRun = now.AddDate(10000, 0, 0)

	if err := state.Save(invalid); err == nil {
		t.Fatal("saved a time outside the JSON range")
	}
	if _, err := os.Stat(dir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("state directory after failed encoding: %v", err)
	}

	want := update.Record{
		LastRun: now, Error: "failed trial", Release: "v1", Failures: 1,
		RetryAt: now.Add(10 * time.Minute),
	}
	if err := state.Save(want); err != nil {
		t.Fatal(err)
	}
	if got := state.Load(); got != want {
		t.Errorf("round trip: %+v, want %+v", got, want)
	}

	for name, mode := range map[string]os.FileMode{dir: 0o700, path: 0o600} {
		info, err := os.Stat(name)
		if info == nil || err != nil {
			t.Errorf("stat %s: %v", name, err)

			continue
		}
		// The driver reports ownership where files have Unix permissions.
		if _, known := fileshost.Owner(info); known && info.Mode().Perm() != mode {
			t.Errorf("%s has mode %o, want %o", name, info.Mode().Perm(), mode)
		}
	}

	// A regular file can't stand in for the parent, and a directory can't be replaced.
	if err := (stateFile{filepath.Join(path, "last-run.json")}).Save(want); err == nil {
		t.Error("saved with a file as the parent")
	}
	if err := (stateFile{dir}).Save(want); err == nil {
		t.Error("replaced a directory")
	}

	for folder, only := range map[string]string{filepath.Dir(dir): "state", dir: "last-run.json"} {
		entries, err := os.ReadDir(folder)
		if err != nil || len(entries) != 1 || entries[0].Name() != only {
			t.Errorf("%s after save: %v, %v", folder, entries, err)
		}
	}
}
