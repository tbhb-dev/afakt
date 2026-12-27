// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package kb_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/bootstrap/kb"
)

//nolint:paralleltest // Git configuration is isolated through the environment.
func TestChanged(t *testing.T) {
	root := fixture(t)
	linked := filepath.Join(t.TempDir(), "linked")
	git(t, root, "worktree", "add", "-q", "--detach", linked)

	outside := t.TempDir()

	for _, row := range []struct{ dir, file, root string }{
		{outside, filepath.Join(root, source), root},
		{root, filepath.Join(linked, source), linked},
		{filepath.Join(root, "docs"), "src/content/docs/source.md", root},
		{root, "README.md", ""},
		{outside, source, ""},
		{outside, "page.md", ""},
		{outside, "", ""},
	} {
		got, touched := kb.New().Changed(t.Context(), row.dir, row.file, time.Time{})
		if row.root == "" {
			if got != "" || touched != nil {
				t.Errorf("%q: unexpected checkout %q", row, got)
			}

			continue
		}

		if !sameFile(t, got, row.root) || !touched(source) || touched(bad) {
			t.Errorf("%q: checkout %q", row, got)
		}
	}
}

//nolint:paralleltest // Git configuration is isolated through the environment.
func TestChangedSince(t *testing.T) {
	const page = docs + "removed/deep/page.md"

	root := fixture(t)
	write(t, root, page, "")

	past := time.Now().Add(-time.Hour)

	err := filepath.WalkDir(root, func(name string, _ fs.DirEntry, err error) error {
		// #nosec G122 -- The test owns this folder.
		return errors.Join(err, os.Chtimes(name, past, past))
	})
	if err != nil {
		t.Fatal(err)
	}

	dir, since := filepath.Join(root, "docs"), past.Add(time.Minute)

	got, touched := kb.New().Changed(t.Context(), dir, "", since)
	if got != "" || touched != nil {
		t.Errorf("unexpected checkout %q without a change", got)
	}

	err = os.RemoveAll(filepath.Join(root, docs+"removed"))
	if err != nil {
		t.Fatal(err)
	}

	got, touched = kb.New().Changed(t.Context(), dir, "", since)
	if !sameFile(t, got, root) || !touched(page) || touched(source) || touched("/"+page) {
		t.Errorf("checkout %q after a removal", got)
	}
}

// A file can go and come back while a check runs, so each question looks again.
//
//nolint:paralleltest // The temporary repository needs its own Git environment variables.
func TestDeleteAndRecreateDuringCheck(t *testing.T) {
	const page = docs + "again/page.md"

	root := fixture(t)
	write(t, root, page, "")

	past := time.Now().Add(-time.Hour)

	err := os.Chtimes(filepath.Join(root, page), past, past)
	if err != nil {
		t.Fatal(err)
	}

	_, touched := kb.New().Changed(t.Context(), root, "", past.Add(time.Minute))
	if touched == nil {
		t.Fatal("the new folder doesn't count as a change")
	}

	for step, want := range []bool{false, true, false} {
		if step == 1 {
			err = os.Remove(filepath.Join(root, page))
			if err != nil {
				t.Fatal(err)
			}
		} else if step > 1 {
			write(t, root, page, "")
		}

		if got := touched(page); got != want {
			t.Errorf("step %d: got %t, want %t", step, got, want)
		}
	}
}

func sameFile(t *testing.T, got, want string) bool {
	t.Helper()

	want, err := filepath.EvalSymlinks(want)
	if err != nil {
		t.Fatal(err)
	}

	return filepath.FromSlash(got) == want
}
