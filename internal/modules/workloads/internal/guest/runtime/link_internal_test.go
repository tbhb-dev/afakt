// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package runtime

import (
	"os"
	"path/filepath"
	"testing"
)

// inMnt makes the folder mnt/workload of an image, and returns its path.
func inMnt(t *testing.T, root string) string {
	t.Helper()

	parent := filepath.Join(root, "mnt", "workload")

	err := os.MkdirAll(parent, 0o700)
	if err != nil {
		t.Fatal(err)
	}

	return parent
}

// linked puts the link into the image's files at root, twice, as for a container
// that's made again, and checks that it's in parent and nothing is in outside.
func linked(t *testing.T, root, outside, parent string) {
	t.Helper()

	for range 2 {
		err := linkWorkspace(root)
		if err != nil {
			t.Fatal(err)
		}
	}

	left, err := os.ReadDir(outside)
	if err != nil || len(left) != 0 {
		t.Fatalf("outside the image's files: %v, %v", left, err)
	}

	target, err := os.Readlink(filepath.Join(parent, "workspace"))
	if err != nil || target != "/workspace" {
		t.Errorf("the link leads to %q, %v", target, err)
	}
}

func TestLinkWorkspace(t *testing.T) {
	t.Parallel()

	root, outside := t.TempDir(), t.TempDir()
	linked(t, root, outside, filepath.Join(root, "mnt", "workload"))
}

func TestLinkWorkspaceOverFolder(t *testing.T) {
	t.Parallel()

	root, outside := t.TempDir(), t.TempDir()
	parent := inMnt(t, root)

	err := os.MkdirAll(filepath.Join(parent, "workspace", "old"), 0o700)
	if err != nil {
		t.Fatal(err)
	}

	linked(t, root, outside, parent)
}

// The container's user gets through the folders that the image didn't have.
func TestLinkWorkspaceFolderIsAsOpenAsTheImage(t *testing.T) {
	t.Parallel()

	root := t.TempDir()

	err := linkWorkspace(root)
	if err != nil {
		t.Fatal(err)
	}

	top, err := os.Stat(root)
	if err != nil {
		t.Fatal(err)

		return
	}

	made, err := os.Stat(filepath.Join(root, "mnt", "workload"))
	if err != nil {
		t.Fatal(err)

		return
	}

	if made.Mode().Perm() != top.Mode().Perm() {
		t.Errorf("the folder to the link is %v, and the image's / is %v", made.Mode(), top.Mode())
	}
}

// Safety: the link to the workspace stays inside the image's files, whatever
// links the image has.
func TestLinkWorkspaceOverLink(t *testing.T) {
	t.Parallel()

	root, outside := t.TempDir(), t.TempDir()
	parent := inMnt(t, root)

	err := os.Symlink(outside, filepath.Join(parent, "workspace"))
	if err != nil {
		t.Fatal(err)
	}

	linked(t, root, outside, parent)
}

func TestLinkWorkspaceThroughLink(t *testing.T) {
	t.Parallel()

	root, outside := t.TempDir(), t.TempDir()

	err := os.Symlink(outside, filepath.Join(root, "mnt"))
	if err != nil {
		t.Fatal(err)
	}

	// The link's target counts from the image's root.
	linked(t, root, outside, filepath.Join(root, outside, "workload"))
}
