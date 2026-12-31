// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/knowledge/internal/domain"
)

// checkouts has two checkouts that differ only in their root.
type checkouts struct {
	Sources

	main, linked string
	since        time.Time
	recent       map[string]bool
	exists       map[string]bool
}

func (c *checkouts) Root(_ context.Context, dir, _ string) (string, error) {
	for _, root := range []string{c.main, c.linked} {
		if strings.HasPrefix(dir+string(filepath.Separator), root+string(filepath.Separator)) {
			return root, nil
		}
	}

	return "", errNoRoot
}

func (*checkouts) Relative(_ context.Context, paths domain.Paths) ([]string, error) {
	name, err := filepath.Rel(paths.Root, filepath.Join(paths.Dir, paths.Names[0]))

	return []string{filepath.ToSlash(name)}, err //nolint:wrapcheck // The fake adds nothing to it.
}

func (c *checkouts) Recent(
	_ context.Context, root, folder string, since time.Time,
) (domain.Changes, error) {
	if root != c.main || folder != "docs/src" || !since.Equal(c.since) {
		return domain.Changes{Recent: nil}, errNoView
	}

	return domain.Changes{Recent: c.recent}, nil
}

func (c *checkouts) Exists(_, name string) bool { return c.exists[name] }

func twoCheckouts(t *testing.T) *checkouts {
	t.Helper()

	dir := t.TempDir()

	return &checkouts{
		Sources: nil, main: filepath.Join(dir, "main"), linked: filepath.Join(dir, "linked"),
		since: time.Unix(1, 0), recent: nil, exists: nil,
	}
}

func TestChanged(t *testing.T) {
	t.Parallel()

	sources := twoCheckouts(t)
	outside := filepath.Dir(sources.main)

	for _, row := range []struct{ dir, file, root string }{
		{outside, filepath.Join(sources.main, source), sources.main},
		{sources.main, filepath.Join(sources.linked, source), sources.linked},
		{filepath.Join(sources.main, "docs"), "src/content/docs/source.md", sources.main},
		{sources.main, readme, ""},
		{outside, source, ""},
		{outside, "", ""},
	} {
		got, touched := reader(sources).Changed(t.Context(), row.dir, row.file, time.Time{})
		if got != row.root || (touched == nil) != (row.root == "") {
			t.Errorf("%q: got checkout %q", row, got)
		} else if touched != nil && (!touched(source) || touched(docs+"other.md")) {
			t.Errorf("%q: wrong pages", row)
		}
	}
}

func TestChangedSince(t *testing.T) {
	t.Parallel()

	const page = docs + "removed/deep/page.md"

	sources := twoCheckouts(t)
	dir := filepath.Join(sources.main, "docs")

	got, touched := reader(sources).Changed(t.Context(), dir, "", sources.since)
	if got != "" || touched != nil {
		t.Errorf("checkout %q without a change", got)
	}

	// The folder of a removed one is what changed.
	folder := strings.TrimSuffix(docs, "/")
	sources.recent = map[string]bool{folder: true}
	sources.exists = map[string]bool{folder: true, source: true}

	got, touched = reader(sources).Changed(t.Context(), dir, "", sources.since)
	if got != sources.main || !touched(page) || touched(source) || touched("/"+page) {
		t.Errorf("checkout %q after a removal", got)
	}

	// An old file can come back while a check runs, so each question looks again.
	for _, exists := range []bool{true, false, true} {
		sources.exists[page] = exists

		if touched(page) == exists {
			t.Errorf("exists: %t, and touched too", exists)
		}
	}
}
