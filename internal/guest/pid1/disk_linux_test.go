// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package pid1 //nolint:testpackage // The guest's command has no public name.

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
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
