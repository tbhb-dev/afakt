// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build linux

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

	root := t.TempDir()
	open, link := filepath.Join(root, "open"), filepath.Join(root, "link")

	mode := func() os.FileMode {
		t.Helper()

		info, err := os.Stat(open)
		if err != nil {
			t.Fatal(err)
		}

		return info.Mode().Perm()
	}

	err := errors.Join(
		os.Mkdir(open, 0o700),
		os.Chmod(open, 0o755), // #nosec G302 -- Exercise the refusal and the repair.
		os.Symlink(open, link),
	)
	if err != nil {
		t.Fatal(err)
	}

	err = driver.PrepareDirectory(link)
	if err == nil || mode() != 0o755 {
		t.Errorf("symbolic link: %v, mode %v", err, mode())
	}

	err = driver.PrepareDirectory(open)
	if err != nil || mode() != 0o700 {
		t.Errorf("repair: %v, mode %v", err, mode())
	}

	// Root owns this directory.
	if os.Geteuid() == 0 {
		return
	}

	err = driver.PrepareDirectory("/proc")
	if err == nil || !strings.Contains(err.Error(), `"/proc" must belong to the current user`) {
		t.Errorf("another user's directory: %v", err)
	}
}

func TestSocketLimit(t *testing.T) {
	t.Parallel()

	var driver Resolver

	// The limit counts bytes, and this letter has two.
	longest := strings.Repeat("s", 105) + "é"
	fits, over := driver.CheckSocket(longest), driver.CheckSocket(longest+"s")

	if fits != nil || over == nil || !errors.Is(over, os.ErrInvalid) {
		t.Errorf("107 bytes: %v, 108 bytes: %v", fits, over)

		return
	}

	for _, want := range []string{longest + "s", "108 bytes", "107-byte limit"} {
		if !strings.Contains(over.Error(), want) {
			t.Errorf("108 bytes error %q missing %q", over, want)
		}
	}
}
