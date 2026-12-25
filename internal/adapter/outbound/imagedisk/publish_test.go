// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package imagedisk_test

import (
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"go.tbhb.dev/afakt/internal/adapter/outbound/imagedisk"
	"go.tbhb.dev/afakt/internal/adapter/outbound/imagedisk/imagedisktest"
)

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

	left, readErr := os.ReadDir(dir)
	if err == nil || readErr != nil || len(left) != 0 {
		t.Fatalf("%v, %d files left, %v", err, len(left), readErr)
	}

	var (
		runs sync.WaitGroup
		errs [2]error
	)

	for i := range errs {
		runs.Go(func() { errs[i] = imagedisk.Publish(t.Context(), disk, good) })
	}

	runs.Wait()

	left, err = os.ReadDir(dir)
	if errors.Join(errs[0], errs[1], err) != nil || len(left) != 1 || left[0].Name() != "disk" {
		t.Errorf("%d files: %v %v %v", len(left), errs[0], errs[1], err)
	}
}
