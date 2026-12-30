// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
)

// failing fails to find the repository or the commit.
type failing struct {
	*repository

	root, commit error
}

func (f failing) Root(context.Context, string, string) (string, error) { return "/", f.root }

func (f failing) ResolveCommit(context.Context, string, string) (string, error) {
	return headCommit, f.commit
}

func TestExport(t *testing.T) {
	t.Parallel()

	const (
		page   = `{"Data": {"type": "Guide"}}`
		broken = "commit c0ffee has unreadable files: " + source + " (Broken.)"
	)

	// The disk has other files than the commit.
	with := func(files map[string]string) *repository {
		sources := onDisk(map[string]string{docs + "disk/page.md": page})
		sources.views[commitView()] = files

		return sources
	}
	good := with(withSchemas(map[string]string{source: page}))
	bad := with(
		withSchemas(map[string]string{source: `{"Data":{"x":"y"},"Unreadable":"Broken."}`}),
	)

	for _, row := range []struct {
		sources       Sources
		filters, want string // The error, or <nil>.
	}{
		{good, "folder:docs folder:.", "<nil>"},
		{good, "folder:" + docs + "disk", "folder: no folder has the path " + docs + "disk"},
		{bad, "", broken},
		{bad, "field.Data.x:y", broken},
		{bad, "typ:Guide", broken},
		{with(map[string]string{readme: ""}), "typ:Guide", errNoPages.Error()},
		{failing{repository: good, root: errNoView, commit: nil}, "", "load repository: no such view"},
		{failing{repository: good, root: nil, commit: errNoView}, "", "read repository revision: no such view"},
	} {
		got, err := reader(row.sources).Export(t.Context(), "", "HEAD", strings.Fields(row.filters))
		hinted, has := errors.AsType[unfetchedError](err)

		if fmt.Sprint(err) != row.want || (len(got.Pages) == 1) != (err == nil) ||
			has != strings.HasPrefix(row.want, "read ") || has && hinted.Hint() != "git fetch" {
			t.Errorf("%q: got %+v, %v", row.filters, got, err)
		}
	}
}
