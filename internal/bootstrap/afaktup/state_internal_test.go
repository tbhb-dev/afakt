// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktup

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/outbound/installation"
	"go.tbhb.dev/afakt/internal/app/update"
	fileshost "go.tbhb.dev/afakt/internal/driver/files/host"
	"go.tbhb.dev/afakt/internal/driver/programs"
	"go.tbhb.dev/afakt/internal/driver/programs/host"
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
		err := os.WriteFile(path, []byte(input), 0o600)
		if err != nil {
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

	want := update.Record{
		LastRun: now, Error: "failed trial", Release: "v1", Failures: 1,
		RetryAt: now.Add(10 * time.Minute),
	}

	err := state.Save(want)
	if err != nil {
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

	checkEntry(t, dir, filepath.Base(path))
}

func TestSaveRecordFailure(t *testing.T) {
	t.Parallel()

	parent := t.TempDir()
	dir := filepath.Join(parent, "state")
	state := stateFile{filepath.Join(dir, "last-run.json")}

	var invalid, empty update.Record

	invalid.LastRun = time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC)

	err := state.Save(invalid)
	if err == nil {
		t.Fatal("saved a time outside the JSON range")
	}

	_, err = os.Stat(dir)
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("state directory after failed encoding: %v", err)
	}

	err = state.Save(empty)
	if err != nil {
		t.Fatal(err)
	}

	for _, path := range []string{dir, filepath.Join(state.path, "child")} {
		err = (stateFile{path}).Save(empty)
		if err == nil {
			t.Errorf("saved a record to %s", path)
		}
	}

	checkEntry(t, parent, "state")
	checkEntry(t, dir, filepath.Base(state.path))
}

func checkEntry(t *testing.T, folder, only string) {
	t.Helper()

	entries, err := os.ReadDir(folder)
	if err != nil || len(entries) != 1 || entries[0].Name() != only {
		t.Errorf("%s after save: %v, %v", folder, entries, err)
	}
}

func TestScheduleJob(t *testing.T) {
	t.Parallel()

	inst := installation.New(programs.Folders{Root: "/root", Commands: "/bin"}, host.Driver{})
	got := (schedule{inst}).job()
	exe := host.Driver{}.Executable("afaktup")
	want := []string{filepath.Join("/root", "updater", exe), "update"}

	if got.Name != "updater" || !slices.Equal(got.Command, want) || got.Every != 5*time.Minute {
		t.Fatalf("job = %+v; want updater %v every 5m", got, want)
	}
}
