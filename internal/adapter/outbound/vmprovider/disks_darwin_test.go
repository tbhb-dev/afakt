// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider //nolint:testpackage // Damage a disk under its private names.

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestPrepareDisksTogether(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()

	var group sync.WaitGroup

	failures := make([]error, 8)

	for i := range failures {
		group.Go(func() { failures[i] = PrepareDisks(dir) })
	}

	group.Wait()

	err := errors.Join(failures...)
	if err != nil {
		t.Fatal(err)
	}

	for _, name := range []string{"scratch", workspaceDisk} {
		info, err := os.Stat(filepath.Join(dir, name))
		if err != nil || info.Size() != diskSize || info.Mode().Perm() != privateFile {
			t.Fatalf("%s: %v, %v", name, info, err)
		}
	}

	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 3 {
		t.Fatalf("expected two disks and one mark: %v, %v", entries, err)
	}
}

// A disk with contents is refused unless it is a sound ext4 file system, marked
// new or not, and is left as it was.
func TestDamagedDiskRefused(t *testing.T) {
	t.Parallel()

	// An ext4 magic number over a checksum that does not match.
	badSum := make([]byte, 4096)
	copy(badSum[1024+0x38:], []byte{0x53, 0xEF})
	copy(badSum[1024+0x64:], []byte{0, 4})

	for name, data := range map[string][]byte{
		"data":     bytes.Repeat([]byte("x"), 4096),
		"late":     append(make([]byte, 3<<20), 'x'),
		"checksum": badSum,
	} {
		for _, marked := range []bool{true, false} {
			dir := t.TempDir()
			path := filepath.Join(dir, workspaceDisk)

			err := os.WriteFile(path, data, privateFile)
			if err == nil && marked {
				err = os.WriteFile(path+newMark, nil, privateFile)
			}

			if err != nil {
				t.Fatal(err)
			}

			err = PrepareDisks(dir)
			if !errors.Is(err, errDamaged) {
				t.Fatalf("%s, marked %t: %v", name, marked, err)
			}

			//nolint:gosec // The disk is inside the test temporary directory.
			after, err := os.ReadFile(path)
			if err != nil || sha256.Sum256(after) != sha256.Sum256(data) {
				t.Fatalf("%s changed: %v", name, err)
			}
		}
	}
}

func TestEmptyUnmarkedDiskRefused(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()

	err := os.WriteFile(filepath.Join(dir, workspaceDisk), make([]byte, 4096), privateFile)
	if err != nil {
		t.Fatal(err)
	}

	err = PrepareDisks(dir)
	if !errors.Is(err, errDamaged) {
		t.Fatal(err)
	}
}

func TestControlPathLimit(t *testing.T) {
	t.Parallel()

	var provider Provider

	// 70 bytes of state folder make a socket path of 103.
	provider.State = "/" + strings.Repeat("a", 69)

	err := provider.CheckControlPath()
	if err != nil {
		t.Fatal(err)
	}

	provider.State += "a"

	err = provider.CheckControlPath()
	if !errors.Is(err, os.ErrInvalid) {
		t.Fatal(err)
	}
}
