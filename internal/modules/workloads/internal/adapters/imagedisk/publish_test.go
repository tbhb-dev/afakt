// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package imagedisk_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/imagedisk"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/imagedisk/imagedisktest"
)

// onlyLock is what a cache without a disk has in its folder.
const onlyLock = "lock"

// left names the files in dir.
func left(t *testing.T, dir string) string {
	t.Helper()

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}

	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name())
	}

	return strings.Join(names, " ")
}

func TestPublishLeavesOnlyAWholeDisk(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	disk := filepath.Join(dir, "disk")
	entries := []imagedisktest.Entry{imagedisktest.File("name", "data")}
	path, desc, diffID := blob(t, gzipped, entries)
	good := imagedisk.Blob(t.Context(), path, desc, diffID)
	desc.Size++
	lying := imagedisk.Blob(t.Context(), path, desc, diffID)

	err := imagedisk.Publish(t.Context(), disk, good, lying)

	if got := left(t, dir); err == nil || got != onlyLock {
		t.Fatalf("%v, and the folder has %q", err, got)
	}

	var (
		runs sync.WaitGroup
		errs [2]error
	)

	for i := range errs {
		runs.Go(func() { errs[i] = imagedisk.Publish(t.Context(), disk, good) })
	}

	runs.Wait()

	if got := left(t, dir); errors.Join(errs[0], errs[1]) != nil || got != "disk lock" {
		t.Errorf("the folder has %q: %v %v", got, errs[0], errs[1])
	}
}
