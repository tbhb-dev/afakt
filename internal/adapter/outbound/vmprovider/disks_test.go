// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build darwin || linux

package vmprovider //nolint:testpackage // Damage a disk under its private names.

import (
	"bytes"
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

	made := errors.Join(failures...)
	for _, name := range []string{"scratch", workspaceDisk} {
		info, err := os.Stat(filepath.Join(dir, name))
		if made != nil || err != nil || info == nil ||
			info.Size() != diskSize || info.Mode().Perm() != privateFile {
			t.Fatalf("%s: %v, %v", name, info, err)
		}
	}
}

// A disk that is neither an ext4 file system nor empty and marked new is
// refused, and left as it was.
func TestDamagedDiskRefused(t *testing.T) {
	t.Parallel()

	data := bytes.Repeat([]byte("x"), 4096)

	for name, test := range map[string]struct {
		data   []byte
		marked bool
	}{
		"data":             {data, false},
		"marked data":      {data, true},
		"marked late data": {append(make([]byte, 3<<20), 'x'), true},
		"unmarked zeros":   {make([]byte, 4096), false},
	} {
		dir := t.TempDir()
		path := filepath.Join(dir, workspaceDisk)

		err := os.WriteFile(path, test.data, privateFile)
		if test.marked {
			err = errors.Join(err, os.WriteFile(path+newMark, nil, privateFile))
		}

		err = errors.Join(err, PrepareDisks(dir))
		if !errors.Is(err, errDamaged) {
			t.Fatalf("%s: %v", name, err)
		}

		//nolint:gosec // The disk is inside the test temporary directory.
		after, err := os.ReadFile(path)
		if err != nil || !bytes.Equal(after, test.data) {
			t.Fatalf("%s changed: %v", name, err)
		}
	}
}

// Only a local workload with a blank disk marked new gets the script, linked or
// not.
func TestFirstBootGate(t *testing.T) {
	t.Parallel()

	var plan boot

	plan.Assets = t.TempDir()
	path, moved := filepath.Join(plan.Assets, workspaceDisk), filepath.Join(t.TempDir(), "disk")
	made := errors.Join(PrepareDisks(plan.Assets), os.Rename(path, moved),
		os.Rename(path+newMark, moved+newMark), os.Symlink(moved, path), PrepareDisks(plan.Assets))
	local, localErr := plan.firstBoot("panic=1", path)

	used := filepath.Join(t.TempDir(), "used")
	wrote := os.WriteFile(used, append(make([]byte, 3<<20), 'x'), privateFile)
	written, writtenErr := plan.firstBoot("", used)
	_, missingErr := plan.firstBoot("", used+"-missing")

	plan.Managed = true
	managed, managedErr := plan.firstBoot("", path)
	plan.Managed = false
	removed := os.Remove(moved + newMark)
	unmarked, unmarkedErr := plan.firstBoot("", path)

	err := errors.Join(made, localErr, wrote, writtenErr, managedErr, removed, unmarkedErr)
	if err != nil || !strings.HasPrefix(local, "panic=1 rdinit=") {
		t.Fatal(err, local)
	}

	if written != "" || managed != "" || unmarked != "" {
		t.Fatal(written != "", managed != "", unmarked != "")
	}

	if !errors.Is(missingErr, os.ErrNotExist) {
		t.Fatal(missingErr)
	}
}
