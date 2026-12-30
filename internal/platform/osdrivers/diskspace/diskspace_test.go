// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package diskspace_test

import (
	"errors"
	"io/fs"
	"path/filepath"
	"testing"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/diskspace"
)

func TestFree(t *testing.T) {
	t.Parallel()

	folder := t.TempDir()

	free, err := diskspace.Free(folder)
	if err != nil || free == 0 {
		t.Errorf("got %d bytes, %v", free, err)
	}

	free, err = diskspace.Free(filepath.Join(folder, "missing"))
	if !errors.Is(err, fs.ErrNotExist) || free != 0 {
		t.Errorf("a missing folder: got %d bytes, %v", free, err)
	}
}
