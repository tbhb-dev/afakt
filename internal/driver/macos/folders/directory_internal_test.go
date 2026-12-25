// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build darwin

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

	open, link := t.TempDir(), filepath.Join(t.TempDir(), "link")

	err := errors.Join(
		os.Chmod(open, 0o755), // #nosec G302 -- Exercise the repair.
		os.Symlink(open, link),
		driver.PrepareDirectory(open),
	)

	info, statErr := os.Stat(open)
	if err != nil || statErr != nil || info.Mode().Perm() != 0o700 {
		t.Errorf("repair: %v, %v, %v", err, info, statErr)
	}

	err = driver.PrepareDirectory(link)
	if err == nil {
		t.Error("prepared a symbolic link")
	}
}

func TestSocketLimit(t *testing.T) {
	t.Parallel()

	var driver Resolver

	// The limit counts bytes, and this letter has two.
	longest := strings.Repeat("s", 101) + "é"
	fits, over := driver.CheckSocket(longest), driver.CheckSocket(longest+"s")

	if fits != nil || over == nil || !errors.Is(over, os.ErrInvalid) {
		t.Errorf("103 bytes: %v, 104 bytes: %v", fits, over)

		return
	}

	for _, want := range []string{longest + "s", "104 bytes", "103-byte limit"} {
		if !strings.Contains(over.Error(), want) {
			t.Errorf("104 bytes error %q missing %q", over, want)
		}
	}
}
