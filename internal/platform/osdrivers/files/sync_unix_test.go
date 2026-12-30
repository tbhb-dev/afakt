// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build unix

package files_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/files"
)

func TestSyncFolder(t *testing.T) {
	t.Parallel()

	folder := t.TempDir()

	err := files.SyncFolder(folder)
	if err != nil {
		t.Errorf("a folder: %v", err)
	}

	err = files.SyncFolder(filepath.Join(folder, "no"))
	if !errors.Is(err, os.ErrNotExist) {
		t.Errorf("without a folder: %v", err)
	}
}
