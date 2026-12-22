// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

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
		if err == nil && test.marked {
			err = os.WriteFile(path+newMark, nil, privateFile)
		}

		if err != nil {
			t.Fatal(err)
		}

		err = PrepareDisks(dir)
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

// 70 bytes of state folder make a socket path of 103.
func TestControlPathLimit(t *testing.T) {
	t.Parallel()

	var fits, deep Provider

	fits.State, deep.State = "/"+strings.Repeat("a", 69), "/"+strings.Repeat("a", 70)

	err := deep.CheckControlPath()
	if fits.CheckControlPath() != nil || !errors.Is(err, os.ErrInvalid) {
		t.Fatal(err)
	}
}
