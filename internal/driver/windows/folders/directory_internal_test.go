// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build windows

package folders

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPrepareDirectory(t *testing.T) {
	t.Parallel()

	var driver Resolver

	path := filepath.Join(t.TempDir(), "parent", "created")
	// A second start finds the directory in place.
	err := errors.Join(driver.PrepareDirectory(path), driver.PrepareDirectory(path))

	info, statErr := os.Stat(path)
	if err != nil || statErr != nil || !info.IsDir() {
		t.Errorf("created: %v, %v, %v", err, info, statErr)
	}
}

func TestSocketLimit(t *testing.T) {
	t.Parallel()

	var driver Resolver

	// The limit counts bytes, and this letter has two.
	longest := strings.Repeat("s", 105) + "é"
	fits, over := driver.CheckSocket(longest), driver.CheckSocket(longest+"s")

	if fits != nil || !errors.Is(over, os.ErrInvalid) {
		t.Errorf("107 bytes: %v, 108 bytes: %v", fits, over)
	}
}
