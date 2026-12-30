// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package pid1 //nolint:testpackage // The guest's command has no public name.

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"testing/synctest"
	"time"
)

//nolint:cyclop // It builds a small /sys first.
func TestFindDisk(t *testing.T) {
	t.Parallel()

	blocks := t.TempDir()

	for device, link := range map[string]string{
		"sda": "../../../0:0:0:1", "sdb": "../../../0:0:0:0", "loop0": "", "vda": "",
	} {
		folder := filepath.Join(blocks, device)

		err := os.Mkdir(folder, 0o700)
		if err == nil && link != "" {
			err = os.Symlink(link, filepath.Join(folder, "device"))
		}

		if err != nil {
			t.Fatal(err)
		}
	}

	err := os.WriteFile(filepath.Join(blocks, "vda", "serial"), []byte("afakt-work\n"), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	for _, test := range []struct{ arguments, id, want string }{
		{"panic=1", "work", "vda"},
		{"panic=1 afakt.luns=base,work", "work", "sda"},
		{"afakt.luns=base,work panic=1", "base", "sdb"},
		{"afakt.luns=base,work", "scratch", ""},
		{"panic=1", "base", ""},
	} {
		got, err := findDisk(blocks, test.arguments, test.id)
		if got != test.want || (err != nil) != (test.want == "") {
			t.Errorf("%q in %q = %q, %v; want %q", test.id, test.arguments, got, err, test.want)
		}

		if err != nil && !errors.Is(err, errDisk) {
			t.Errorf("%q in %q: %v", test.id, test.arguments, err)
		}
	}
}

// addDisk adds a disk to a small /sys, and its node to a small /dev.
func addDisk(blocks, nodes string) error {
	return errors.Join(
		os.Mkdir(filepath.Join(blocks, "vda"), 0o700),
		os.WriteFile(filepath.Join(blocks, "vda", "serial"), []byte("afakt-work\n"), 0o600),
		os.WriteFile(filepath.Join(nodes, "vda"), nil, 0o600),
	)
}

func TestWaitForDisk(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		after time.Duration
		err   error
	}{
		"there":   {0, nil},
		"late":    {diskLimit / 2, nil},
		"missing": {2 * diskLimit, errDisk},
	} {
		blocks, nodes := t.TempDir(), t.TempDir()

		synctest.Test(t, func(t *testing.T) {
			began := time.Now()
			added := make(chan error, 1)

			if test.after == 0 {
				added <- addDisk(blocks, nodes)
			} else {
				time.AfterFunc(test.after, func() { added <- addDisk(blocks, nodes) })
			}

			node, err := waitForDisk(blocks, nodes, "panic=1", "work")
			waited := time.Since(began)

			if !errors.Is(err, test.err) || (err == nil) != (node == filepath.Join(nodes, "vda")) {
				t.Errorf("%s: %q, %v", name, node, err)
			}

			if waited > min(test.after, diskLimit)+diskPause {
				t.Errorf("%s: waited %v", name, waited)
			}

			err = <-added
			if err != nil {
				t.Error(err)
			}
		})
	}
}

// A disk is only blank when its last megabyte is too.
func TestBlank(t *testing.T) {
	t.Parallel()

	const size = 8 * scanSize

	path := filepath.Join(t.TempDir(), "disk")

	err := errors.Join(os.WriteFile(path, nil, 0o600), os.Truncate(path, size), blank(path))
	if err != nil {
		t.Fatalf("an empty disk: %v", err)
	}

	err = os.WriteFile(path, append(make([]byte, size-1), 'x'), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	err = blank(path)
	if !errors.Is(err, errScratch) {
		t.Fatalf("data in the last megabyte: %v", err)
	}
}
