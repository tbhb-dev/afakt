// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build unix

package config_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"go.tbhb.dev/afakt/internal/config"
)

func TestPrepareDirectory(t *testing.T) {
	t.Parallel()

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

	err = config.PrepareDirectory(link)
	if err == nil || mode() != 0o755 {
		t.Errorf("symbolic link: %v, mode %v", err, mode())
	}

	err = config.PrepareDirectory(open)
	if err != nil || mode() != 0o700 {
		t.Errorf("repair: %v, mode %v", err, mode())
	}

	// Root owns the root directory, so as root this would change its mode.
	if os.Geteuid() == 0 {
		return
	}

	err = config.PrepareDirectory("/")
	if !errors.Is(err, os.ErrPermission) {
		t.Errorf("another user's directory: %v", err)
	}
}
