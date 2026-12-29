// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package hostresources_test

import (
	"errors"
	"io/fs"
	"path/filepath"
	"testing"

	"go.tbhb.dev/afakt/internal/adapter/outbound/hostresources"
)

func TestFree(t *testing.T) {
	t.Parallel()

	var host hostresources.Host

	folder := t.TempDir()

	free, err := host.Free(folder)
	if err != nil || free == 0 {
		t.Errorf("got %d bytes, %v", free, err)
	}

	_, err = host.Free(filepath.Join(folder, "missing"))
	if !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a missing folder: %v", err)
	}
}

func TestTotalMemory(t *testing.T) {
	t.Parallel()

	var host hostresources.Host

	total, err := host.TotalMemory()
	if (err == nil) == (total == 0) {
		t.Errorf("got %d bytes, %v", total, err)
	}
}
