// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package kb

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/domain/kb"
	"go.tbhb.dev/afakt/internal/domain/kblint"
	"go.tbhb.dev/afakt/internal/domain/kbquery"
)

func pageAt(t *testing.T, corpus *kb.Corpus, name string) *kb.Page {
	t.Helper()

	if corpus != nil {
		if page := corpus.At(name); page != nil {
			return page
		}
	}

	t.Fatalf("no page %s", name)

	return new(kb.Page)
}

func TestLoad(t *testing.T) {
	t.Parallel()

	const oneMiB = 1024 * 1024 // A number of its own, so that it notices another limit.

	padded := func(size int) string { return "{}" + strings.Repeat(" ", size-len("{}")) }
	sources := onDisk(withSchemas(map[string]string{
		source:                         linkToGone,
		docs + "full.md":               padded(oneMiB),
		docs + "large.md":              padded(oneMiB + 1),
		"docs/src/records/config.yaml": "Not a page",
	}))

	report, now, err := reader(sources).Load(t.Context(), "", "", nil, nil)
	if err != nil || report.Pages != 3 {
		t.Fatalf("%d pages, %v", report.Pages, err)
	}

	checkPagesByRule(t, report, map[kblint.Name]string{
		brokenLink: source, unreadable: docs + "large.md",
	})

	large := pageAt(t, now, docs+"large.md")
	if large.Unreadable != "Page exceeds 1 MiB." || large.Source != nil {
		t.Errorf("large page: %q with %d bytes", large.Unreadable, len(large.Source))
	}
}

func TestCancelled(t *testing.T) {
	t.Parallel()

	sources := onDisk(withSchemas(map[string]string{source: "{}"}))

	early, cancel := context.WithCancel(t.Context())
	cancel()

	_, now, err := reader(sources).Load(early, "", "", nil, nil)
	if now != nil || !errors.Is(err, context.Canceled) {
		t.Errorf("load after a cancellation: %v", err)
	}

	_, err = reader(sources).Query(early, "", "", nil)
	if !errors.Is(err, context.Canceled) {
		t.Errorf("query after a cancellation: %v", err)
	}

	late, cancel := context.WithCancel(t.Context())
	schemas := textSchemas{func(*kb.Page) []kblint.Failure {
		cancel()

		return nil
	}}

	_, _, err = NewReader(sources, jsonParsers{}, schemas).Load(late, "", "", nil, nil)
	if !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled during the check: %v", err)
	}
}

func TestWithoutPages(t *testing.T) {
	t.Parallel()

	_, now, err := reader(new(repository)).Load(t.Context(), "", "", nil, nil)
	if now != nil || !errors.Is(err, errNoView) {
		t.Errorf("no view: %v", err)
	}

	files := map[string]string{readme: ""}
	sources := onDisk(files)
	sources.views[kb.ViewSpec{Root: "/", Commit: "", Kind: kb.DirectoryView}] = files

	// Nothing to check needs no schemas.
	report, _, err := NewReader(sources, nil, nil).Load(t.Context(), "", "", nil, nil)
	if err != nil || report.Pages != 0 {
		t.Errorf("checkout: %d pages, %v", report.Pages, err)
	}

	_, now, err = reader(sources).Load(t.Context(), "", "/", nil, nil)
	if now != nil || !errors.Is(err, errEmptyTree) || !strings.Contains(err.Error(), `"/"`) {
		t.Errorf("folder: %v", err)
	}

	// The unknown filter would be a usage error, but only the files can tell.
	_, err = reader(sources).Query(t.Context(), "", "/", []string{"typ:Fruit"})
	if !errors.Is(err, errEmptyTree) {
		t.Errorf("query: %v", err)
	}
}

func TestAbsentPage(t *testing.T) {
	t.Parallel()

	const gone = docs + "gone.md"

	for _, row := range []struct {
		page, tree string
		base       map[string]string
		want       error
	}{
		{gone, "", map[string]string{gone: ""}, nil},
		{gone, "", map[string]string{}, errMissingPage},
		{gone, "", nil, errNoAncestor},
		{gone, "/", nil, errMissingPage},
		{readme, "", nil, errMissingPage},
	} {
		files := withSchemas(map[string]string{source: linkToGone})
		sources := onDisk(files)
		sources.views[kb.ViewSpec{Root: "/", Commit: "", Kind: kb.DirectoryView}] = files

		if row.base != nil {
			sources.views[commitView(baseCommit)] = row.base
		}

		report, now, err := reader(sources).Load(t.Context(), "", row.tree, []string{row.page}, nil)
		if !errors.Is(err, row.want) {
			t.Errorf("%+v: got %v", row, err)
		}

		if err == nil {
			checkPagesByRule(t, report, map[kblint.Name]string{brokenLink: source})

			if now == nil || now.At(gone) != nil {
				t.Errorf("%+v: the deleted page is still there", row)
			}
		}
	}
}

// Each page has one mistake for its schema and one for another rule.
func TestSelectedPages(t *testing.T) {
	t.Parallel()

	files, all := withSchemas(make(map[string]string)), make([]string, 20)
	for index := range all {
		all[index] = fmt.Sprintf("%sp%02d.md", docs, index)
		files[all[index]] = linkToGone
	}

	schemas := textSchemas{func(*kb.Page) []kblint.Failure { return failureOf(badValue) }}
	one := all[7:8]

	for name, row := range map[string]struct {
		pages         []string
		changed       func(string) bool
		schema, links []string // The pages with each mistake.
	}{
		"all pages":    {nil, nil, all, all},
		"one page":     {one, nil, one, one},
		"changed page": {nil, func(page string) bool { return page == one[0] }, one, all},
		"no page":      {nil, func(string) bool { return false }, nil, all},
	} {
		report, _, err := NewReader(onDisk(files), jsonParsers{}, schemas).
			Load(t.Context(), "", "", row.pages, row.changed)
		if err != nil {
			t.Fatal(err)
		}

		found := pagesByRule(report)
		if !slices.Equal(found[badValue], row.schema) ||
			!slices.Equal(found[brokenLink], row.links) || report.Pages != len(all) {
			t.Errorf("%s: %d pages, %v", name, report.Pages, found)
		}
	}
}

// The commit has another schema and another page than the disk.
func TestEachViewUsesItsSchemas(t *testing.T) {
	t.Parallel()

	const page = `{"Data": {"status": "old", "disk-status": "disk", "x-afakt-paths": ["code/"]}}`

	files := withSchemas(map[string]string{source: page})
	files[schemaFile] = "disk-status"
	sources := onDisk(files)
	sources.views[commitView(headCommit)] = withSchemas(map[string]string{source: page})

	_, now, err := reader(sources).Load(t.Context(), "", "", nil, nil)
	if status := pageAt(t, now, source).Status(); err != nil || status != "disk" {
		t.Errorf("disk: status %q, %v", status, err)
	}

	got, err := reader(sources).Assemble(
		t.Context(), "", "HEAD", []string{"code/new.go"}, []string{"none"},
	)
	if err != nil {
		t.Fatal(err)
	}

	items := slices.Concat(got.Binding, got.Index)
	if got.Commit != headCommit || len(got.Gaps) != 1 || len(items) != 1 ||
		items[0].Status != "old" {
		t.Errorf("commit: %+v", got)
	}
}

// Names start at the folder of the command, and none may leave the repository.
func TestNamesStartAtFolder(t *testing.T) {
	t.Parallel()

	files := withSchemas(map[string]string{source: "{}"})

	for name, row := range map[string]struct {
		inside string
		links  bool
		run    func(r *Reader, name string) error
	}{
		"load": {source, true, func(r *Reader, name string) error {
			_, _, err := r.Load(t.Context(), "/docs", "", []string{name}, nil)

			return err
		}},
		"query": {"docs", true, func(r *Reader, name string) error {
			_, err := r.Query(t.Context(), "/docs", "", []string{"folder:" + name})

			return err
		}},
		// The commit can have other links than the disk, so nobody follows those.
		"assemble": {source, false, func(r *Reader, name string) error {
			_, err := r.Assemble(t.Context(), "/docs", "HEAD", []string{name}, nil)

			return err
		}},
	} {
		sources := onDisk(files)
		sources.views[commitView(headCommit)] = files

		err := row.run(reader(sources), row.inside)
		if err != nil {
			t.Errorf("%s: %v", name, err)
		}

		want := kb.Paths{
			Root: "/", Dir: "/docs", Names: []string{row.inside}, ResolveLinks: row.links,
		}

		if len(sources.asked) == 0 {
			t.Errorf("%s: asked for no path", name)
		}

		for _, got := range sources.asked {
			if !reflect.DeepEqual(got, want) {
				t.Errorf("%s: asked for %+v, want %+v", name, got, want)
			}
		}

		err = row.run(reader(sources), above)
		if err == nil || !strings.Contains(err.Error(), "outside") {
			t.Errorf("%s: outside the repository: got %v", name, err)
		}
	}
}

func TestQueryAnswer(t *testing.T) {
	t.Parallel()

	sources := onDisk(withSchemas(map[string]string{
		source:           `{"Data": {"type": "Fruit", "title": "Pear", "tags": ["green"]}}`,
		docs + "tree.md": `{"Data": {"type": "Fruit"}}`,
		docs + "bad.md":  "invalid",
	}))

	got, err := reader(sources).Query(t.Context(), "", "", []string{"type:Fruit", "tag:green"})

	want := kbquery.Answer{
		Results: []kbquery.Result{{
			ID: "", Path: source, Type: "Fruit", Status: "", Title: "Pear", Description: "",
		}},
		Read: 2, Unreadable: []string{docs + "bad.md"}, Unmatched: nil,
	}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, %v; want %+v", got, err, want)
	}
}

// watched records the folders that a command lists.
type watched struct {
	*repository

	folders []string
}

type watchedView struct {
	View

	sources *watched
}

//nolint:ireturn // The interface Sources asks for a View.
func (w *watched) Open(ctx context.Context, spec kb.ViewSpec) (View, error) {
	view, err := w.repository.Open(ctx, spec)

	return watchedView{View: view, sources: w}, err
}

func (v watchedView) List(ctx context.Context, prefix string) ([]string, error) {
	v.sources.folders = append(v.sources.folders, prefix)

	names, err := v.View.List(ctx, prefix)

	return names, errors.Join(err)
}

// Each file that a query lists on disk costs a look at it, and most files of a
// checkout are outside the docs.
func TestQueryListsOnlyDocs(t *testing.T) {
	t.Parallel()

	files := withSchemas(map[string]string{source: "{}", readme: ""})
	sources := &watched{repository: onDisk(files), folders: nil}

	got, err := reader(sources).Query(t.Context(), "", "", nil)
	if err != nil || got.Read != 1 {
		t.Fatalf("read %d, %v", got.Read, err)
	}

	if want := []string{"docs/src/", "docs/cue/"}; !slices.Equal(sources.folders, want) {
		t.Errorf("listed %q, want %q", sources.folders, want)
	}
}

// A page can relate to a file outside the docs. That file isn't missing.
func TestAssembleKnowsFilesOutsideDocs(t *testing.T) {
	t.Parallel()

	sources := onDisk(nil)
	sources.views[commitView(headCommit)] = withSchemas(map[string]string{
		source: `{"Data": {"x-afakt-relations": {"describes": ["../../../../README.md"]}}}`,
		readme: "",
	})

	got, err := reader(sources).Assemble(t.Context(), "", "HEAD", []string{source}, nil)
	if want := readme + " has no knowledge base page."; err != nil ||
		!slices.Contains(got.Gaps, want) {
		t.Errorf("gaps %q, %v; want %q", got.Gaps, err, want)
	}
}
