// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build linux

package agent

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

// The resolver's file is written in place, keeps its mode, and is never made: a container has mounted the one that
// /init made.
func TestSetResolver(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "resolv.conf")

	err := setResolver(path, "nameserver 127.0.0.53\n")
	if !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("without the file: %v", err)
	}

	err = errors.Join(
		os.WriteFile(path, []byte("what was there before, and longer\n"), 0o400),
		os.Chmod(path, 0o600),
	)
	if err != nil {
		t.Fatal(err)
	}

	before := stat(t, path)

	err = setResolver(path, "nameserver 127.0.0.53\n")
	if err != nil {
		t.Fatal(err)
	}

	after := stat(t, path)
	if !os.SameFile(before, after) || after.Mode() != before.Mode() {
		t.Errorf("the file changed: %v, %v", before.Mode(), after.Mode())
	}

	got, err := os.ReadFile(filepath.Clean(path))
	if err != nil || string(got) != "nameserver 127.0.0.53\n" {
		t.Errorf("got %q and %v", got, err)
	}
}

func stat(t *testing.T, path string) fs.FileInfo {
	t.Helper()

	info, err := os.Stat(path)
	if err != nil || info == nil {
		panic(err) // nilaway doesn't see that t.Fatal ends the test
	}

	return info
}
