// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package program

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"go.tbhb.dev/afakt/internal/support/files"
)

// The folders of version v1, before and after its cleanup.
const (
	installed = "versions/v1"
	removed   = "staging/" + Removed + "v1"
)

// install makes a version's folder in root, and returns it with its lock file.
func install(t *testing.T, root, name string) (string, string) {
	t.Helper()

	folder := filepath.Join(root, name)
	inUse := filepath.Join(folder, InUse)

	err := errors.Join(os.MkdirAll(folder, 0o700), files.Create(inUse))
	if err != nil {
		t.Fatal(err)
	}

	return folder, inUse
}

//nolint:paralleltest // Each case reads the one lock that the process keeps.
func TestHold(t *testing.T) {
	for name, test := range map[string]struct {
		folder, deleted string // No file has the name "-".
		want            error
		holds           bool
	}{
		"installed":                      {installed, "-", nil, true},
		"outside versions":               {"elsewhere/v1", "-", nil, false},
		"another version":                {"versions/v2", "-", errChanging, false},
		"cleanup moved it":               {removed, "-", errChanging, false},
		"the folder is gone":             {installed, ".", errChanging, false},
		"somebody deleted the lock file": {installed, InUse, nil, false},
	} {
		folder, _ := install(t, t.TempDir(), test.folder)
		held = nil

		removeErr := os.RemoveAll(filepath.Join(folder, test.deleted))

		err := hold(folder, "v1")
		if removeErr != nil || !errors.Is(err, test.want) || (held != nil) != test.holds {
			t.Errorf("%s: %v, with the lock %v", name, err, held)
		}
	}
}

// Each check gets what a race leaves behind: the old version is in staging, and a
// new one has its place.
func TestHoldRefusesDuringCleanup(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	old, oldLock := install(t, root, removed)
	folder, inUse := install(t, root, installed)

	lock, lockErr := files.TryLock(oldLock, files.Shared)
	cleanup, cleanupErr := files.TryLock(inUse, files.Exclusive)
	opened, openErr := os.Open(old) //nolint:gosec // The test's own folder.

	err := errors.Join(lockErr, cleanupErr, openErr)
	if err != nil || lock == nil || cleanup == nil || opened == nil {
		t.Fatal(err)

		return // For the nil analyzer.
	}

	defer func() { _ = opened.Close() }()

	for name, err := range map[string]error{
		"cleanup has the lock":         hold(folder, "v1"),
		"replaced after the lock":      keep(lock, inUse),
		"reinstalled before the check": checkDamage(folder),
	} {
		if !errors.Is(err, errChanging) {
			t.Errorf("%s: %v", name, err)
		}
	}

	err = errors.Join(cleanup.Unlock(), os.Remove(inUse), checkMissing(opened, folder))
	if !errors.Is(err, errChanging) {
		t.Errorf("replaced during the check: %v", err)
	}

	_, err = files.TryLock(oldLock, files.Exclusive)
	if err != nil {
		t.Errorf("a refusal kept its lock: %v", err)
	}
}
