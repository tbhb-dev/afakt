// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package gitsnapshot

import (
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/knowledge/internal/domain"
)

const (
	docs   = "docs/src/content/docs/"
	source = docs + "source.md"
)

var _ error = syscall.Errno(0) // errors.Is compares the value.

func symlink(t *testing.T, target, link string) {
	t.Helper()

	const privilegeNotHeld = syscall.Errno(1314) // Windows ERROR_PRIVILEGE_NOT_HELD.

	err := os.Symlink(target, link)
	if errors.Is(err, fs.ErrPermission) || errors.Is(err, privilegeNotHeld) {
		t.Skipf("symlink: %v", err)
	}

	if err != nil {
		t.Fatal(err)
	}
}

// A checkout, and a way to it through a symbolic link.
func TestRelative(t *testing.T) {
	t.Setenv("PATH", t.TempDir()) // Without Git.

	folder := t.TempDir()
	write(t, folder, source, "")

	linked := filepath.Join(t.TempDir(), "checkout")
	symlink(t, folder, linked)

	for _, checkout := range []string{folder, linked} {
		dir := filepath.Join(checkout, "docs")

		root, err := Sources{}.Root(t.Context(), dir, "..")
		if err != nil {
			t.Fatal(err)
		}

		absolute, err := Sources{}.Root(t.Context(), dir, checkout)
		if err != nil || absolute != root {
			t.Errorf("root %s: got %q, %v; want %q", checkout, absolute, err, root)
		}

		names := []string{
			"src", dir, "..", "src/content/docs/source.md", filepath.Join(checkout, source),
			filepath.Join(checkout, docs, "deleted/page.md"),
		}
		want := []string{"docs/src", "docs", ".", source, source, docs + "deleted/page.md"}

		got, err := Sources{}.Relative(t.Context(), domain.Paths{
			Root: root, Dir: dir, Names: names, ResolveLinks: true,
		})
		if err != nil || !slices.Equal(got, want) {
			t.Errorf("from %s: got %q, %v; want %q", dir, got, err, want)
		}

		outside := filepath.Join(t.TempDir(), "outside.md")
		for _, name := range []string{outside, "../../outside.md"} {
			_, err = Sources{}.Relative(t.Context(), domain.Paths{
				Root: root, Dir: dir, Names: []string{name}, ResolveLinks: true,
			})
			if !errors.Is(err, errOutsideRepository) ||
				!strings.Contains(err.Error(), strconv.Quote(name)) {
				t.Errorf("%s: got %v", name, err)
			}
		}
	}
}

// Callers tell from an empty root and a nil view that there's nothing to read.
func TestMissingFolder(t *testing.T) {
	t.Parallel()

	gone := filepath.Join(t.TempDir(), "gone")

	root, err := Sources{}.Root(t.Context(), "", gone)
	if root != "" || !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("root: got %q, %v", root, err)
	}

	view, err := Sources{}.Open(t.Context(), domain.ViewSpec{
		Root: gone, Commit: "", Kind: domain.DirectoryView,
	})
	if view != nil || !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("view: got %v, %v", view, err)
	}
}

func TestHasFolderAndExists(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	write(t, root, source, "")
	symlink(t, "gone", filepath.Join(root, "broken"))
	symlink(t, "docs", filepath.Join(root, "linked"))

	for _, row := range []struct {
		name           string
		folder, exists bool
	}{
		{"docs", true, true},
		{"linked", true, true},
		{source, false, true},
		{"broken", false, true},
		{"gone", false, false},
	} {
		folder := Sources{}.HasFolder(root, row.name)
		exists := Sources{}.Exists(root, row.name)

		if folder != row.folder || exists != row.exists {
			t.Errorf("%s: folder %t, exists %t", row.name, folder, exists)
		}
	}
}

//nolint:paralleltest // The fixture isolates Git configuration through the environment.
func TestRootOutsideRepository(t *testing.T) {
	repository(t)

	_, err := Sources{}.Root(t.Context(), t.TempDir(), "")
	if err == nil || !strings.Contains(err.Error(), "not a git repository") {
		t.Errorf("got %v", err)
	}
}

func TestRecent(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	write(t, root, source, "")
	write(t, root, docs+"removed/page.md", "")

	past := time.Now().Add(-time.Hour)

	err := filepath.WalkDir(root, func(name string, _ fs.DirEntry, err error) error {
		// #nosec G122 -- The test owns this folder.
		return errors.Join(err, os.Chtimes(name, past, past))
	})
	if err != nil {
		t.Fatal(err)
	}

	checkRecent := func(want ...string) {
		t.Helper()

		got, err := Sources{}.Recent(t.Context(), root, "docs/src", past.Add(time.Minute))
		if names := slices.Sorted(maps.Keys(got.Recent)); err != nil || !slices.Equal(names, want) {
			t.Errorf("got %q, %v; want %q", names, err, want)
		}
	}

	checkRecent()
	write(t, root, "README.md", "") // Outside the folder.

	// Removing a page changes the folder that had it.
	err = os.RemoveAll(filepath.Join(root, docs, "removed"))
	if err != nil {
		t.Fatal(err)
	}

	checkRecent(strings.TrimSuffix(docs, "/"))
	write(t, root, source, "changed")
	checkRecent(strings.TrimSuffix(docs, "/"), source)
}

// A Git hook sets variables that name another repository and index.
func TestHookAndNonregularFiles(t *testing.T) {
	root := repository(t)
	write(t, root, source, "old")
	symlink(t, "source.md", filepath.Join(root, docs, "alias.md"))
	runGit(t, root, "add", ".")
	runGit(t, root, "commit", "-qm", "base")
	id := runGit(t, root, "rev-parse", "HEAD")
	runGit(t, root, "update-index", "--add", "--cacheinfo", "160000,"+id+","+docs+"module.md")
	runGit(t, root, "commit", "-qm", "submodule")

	linked := filepath.Join(t.TempDir(), "linked")
	runGit(t, root, "worktree", "add", "-q", "--detach", linked)
	t.Setenv("GIT_INDEX_FILE", filepath.Join(t.TempDir(), "index"))
	runGit(t, linked, "read-tree", "HEAD")
	write(t, linked, source, "new")
	t.Setenv("GIT_DIR", filepath.Join(root, ".git"))

	top, err := Sources{}.Root(t.Context(), filepath.Join(linked, "docs"), "")
	if err != nil {
		t.Fatal(err)
	}

	view, err := Sources{}.Open(
		t.Context(),
		domain.ViewSpec{Root: top, Commit: "", Kind: domain.WorktreeView},
	)
	if err != nil || view == nil {
		t.Fatal(err)

		return
	}

	names, listErr := view.List(t.Context(), "")

	files, err := view.Read(t.Context(), []string{source})
	if errors.Join(listErr, err) != nil || !slices.Equal(names, []string{source}) ||
		string(files.Data[source]) != "new" {
		t.Errorf("got %q with %q, %v", names, files.Data[source], errors.Join(listErr, err))
	}

	err = os.Chmod(filepath.Join(linked, source), 0)
	if err != nil {
		t.Fatal(err)
	}

	// As root, and on Windows, the file stays readable.
	//nolint:gosec // The path is a file in this test's temporary repository.
	_, want := os.ReadFile(filepath.Join(linked, source))

	_, err = view.Read(t.Context(), []string{source})
	if errors.Is(want, fs.ErrPermission) != errors.Is(err, fs.ErrPermission) {
		t.Errorf("read a locked file: got %v, want %v", err, want)
	}
}
