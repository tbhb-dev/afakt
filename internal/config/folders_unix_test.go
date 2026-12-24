// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build unix

package config_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/config"
)

func TestServerSocketPath(t *testing.T) {
	t.Parallel()

	const name = "/server.sock"

	var folders config.Folders

	// The longest path has 103 bytes on a Mac, and 107 on Linux.
	fits := "/" + strings.Repeat("r", 102-len(name))
	for runtime, want := range map[string]string{
		"/home/run": "/home/run" + name, fits: fits + name, fits + "12345": "",
	} {
		folders.Runtime = runtime

		path, err := folders.ServerSocket()
		if path != want || errors.Is(err, os.ErrInvalid) != (want == "") {
			t.Errorf("%s: got %q, %v, want %q", runtime, path, err, want)
		}
	}
}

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
