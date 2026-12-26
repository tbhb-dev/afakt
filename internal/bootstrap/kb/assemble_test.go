// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package kb_test

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"go.tbhb.dev/afakt/internal/bootstrap/kb"
)

// The answer comes from the commit, whatever the index and the disk have now.
//
//nolint:paralleltest // The commit comes from Git with settings in environment variables.
func TestAssemblePinnedDespiteWorktree(t *testing.T) {
	root := repository(t)
	writeSchemas(t, root)
	write(t, root, source, "---\ntype: Guide\ntitle: Committed\nx-afakt-paths: [internal/]\n---\n")
	commit(t, root)

	want := git(t, root, "rev-parse", "HEAD")

	write(t, root, source, "---\ntype: Guide\ntitle: Staged\nx-afakt-paths: [internal/]\n---\n")
	git(t, root, "add", ".")

	err := os.Remove(filepath.Join(root, source))
	if err != nil {
		t.Fatal(err)
	}

	got, err := kb.New().Assemble(
		t.Context(), root, "HEAD", []string{"internal/x"}, []string{"none"},
	)
	if err != nil {
		t.Fatal(err)
	}

	items := slices.Concat(got.Binding, got.Index)
	if got.Commit != want || len(got.Gaps) != 1 ||
		len(items) != 1 || items[0].Title != "Committed" {
		t.Errorf("got %+v, want the page of commit %s and one gap", got, want)
	}
}
