// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build unix

package programs_test

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/programs"
)

func TestVendorFolders(t *testing.T) {
	t.Parallel()

	system := []string{"/opt/homebrew/bin", "/usr/local/bin", "/usr/bin"}
	want := append([]string{"/home/person/.local/bin"}, system...)

	if got := programs.VendorFolders("/home/person"); !slices.Equal(got, want) {
		t.Errorf("folders: %q, want %q", got, want)
	}

	for _, home := range []string{"", "relative"} {
		if got := programs.VendorFolders(home); !slices.Equal(got, system) {
			t.Errorf("folders of %q: %q, want %q", home, got, system)
		}
	}
}

func TestHomeEnvironment(t *testing.T) {
	t.Parallel()

	env, folders, err := programs.HomeEnvironment("/h", "/h/tmp")
	want := []string{
		"HOME=/h", "TMPDIR=/h/tmp", "PATH=/usr/bin:/bin:/usr/sbin:/sbin", "LANG=en_US.UTF-8",
	}

	if err != nil || !slices.Equal(env, want) || len(folders) != 0 || !programs.Direct("/h/x.sh") {
		t.Errorf("environment: %q, %q, %v", env, folders, err)
	}
}

func TestReal(t *testing.T) {
	t.Parallel()

	folder, err := filepath.EvalSymlinks(t.TempDir()) // On a Mac, /tmp is a link.
	if err != nil {
		t.Fatal(err)
	}

	file, link := filepath.Join(folder, "file"), filepath.Join(folder, "link")

	err = os.WriteFile(file, nil, 0o600)
	if err == nil {
		err = os.Symlink(file, link)
	}

	if err != nil {
		t.Fatal(err)
	}

	got, err := programs.Real(link)
	if err != nil || got != file {
		t.Errorf("Real(%q) = %q, %v, want %q", link, got, err, file)
	}

	_, err = programs.Real(filepath.Join(folder, "absent"))
	if err == nil {
		t.Error("Real of nothing has no error")
	}
}
