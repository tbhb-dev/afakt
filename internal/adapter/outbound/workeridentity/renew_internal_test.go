// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workeridentity

import (
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"go.tbhb.dev/afakt/internal/app/workerreport"
	"go.tbhb.dev/afakt/internal/driver/files"
	"go.tbhb.dev/afakt/internal/support/atomicfile"
)

// Safety: the identity changes only to what's saved, and the lock stays held. A failed
// save leaves both as they were.
func TestRenew(t *testing.T) {
	t.Parallel()

	folder := t.TempDir()
	failing := false
	replace := func(path string, data []byte) error {
		if failing {
			return &os.PathError{Op: "write", Path: path + ".123", Err: os.ErrPermission}
		}

		return atomicfile.Replace(path, data)
	}

	identity, err := open(t.Context(), slog.New(slog.DiscardHandler), folder, replace)
	if err != nil || identity == nil {
		t.Fatal(err)

		return // for nilaway, which doesn't see that Fatal ends the test
	}

	t.Cleanup(func() { _ = identity.Close() })

	first, path := identity.ID, filepath.Join(folder, "worker.json")
	before, err := atomicfile.Read(path)
	failing = true
	failed := identity.Renew()
	after, readErr := atomicfile.Read(path)

	if err != nil || readErr != nil || !errors.Is(failed, os.ErrPermission) ||
		identity.ID != first || identity.Run != 1 || string(after) != string(before) {
		t.Fatalf("after a failed save: %v, %+v, %s", failed, identity, after)
	}

	failing = false

	checkRenewed(t, folder, identity, first)
}

// checkRenewed renews, and compares the identity with what the next start would read.
func checkRenewed(t *testing.T, folder string, identity *workerreport.Identity, old string) {
	t.Helper()

	err := identity.Renew()
	saved, readErr := advance(filepath.Join(folder, "worker.json"))

	if err != nil || readErr != nil || identity.ID == old || identity.Run != 1 ||
		saved.ID != identity.ID || saved.Run != 2 {
		t.Errorf("renewed to %+v: %v, saved %+v %v", identity, err, saved, readErr)
	}

	lock, err := files.TryLock(filepath.Join(folder, "worker.lock"), files.Exclusive)
	if !errors.Is(err, files.ErrLocked) {
		t.Errorf("the lock is free: %v", err)

		if lock != nil {
			_ = lock.Unlock()
		}
	}
}
