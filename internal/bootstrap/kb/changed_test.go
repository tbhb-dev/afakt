// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package kb_test

import (
	"path/filepath"
	"testing"

	"go.tbhb.dev/afakt/internal/bootstrap/kb"
)

//nolint:paralleltest // Git configuration is isolated through the environment.
func TestChanged(t *testing.T) {
	root := fixture(t)
	linked := filepath.Join(t.TempDir(), "linked")
	git(t, root, "worktree", "add", "-q", "--detach", linked)

	for _, row := range []struct{ file, root string }{
		{filepath.Join(root, source), root},
		{filepath.Join(linked, source), linked},
		{filepath.Join(root, "README.md"), ""},
		{filepath.Join(t.TempDir(), source), ""},
		{filepath.Join(t.TempDir(), "page.md"), ""},
		{"", ""},
	} {
		got, touched := kb.Changed(t.Context(), row.file)
		if row.root == "" {
			if got != "" || touched != nil {
				t.Errorf("%q: unexpected checkout %q", row.file, got)
			}

			continue
		}

		want, err := filepath.EvalSymlinks(row.root)
		if err != nil {
			t.Fatal(err)
		}

		if filepath.FromSlash(got) != want || !touched(source) || touched(bad) {
			t.Errorf("%q: checkout %q, want %q", row.file, got, want)
		}
	}
}
