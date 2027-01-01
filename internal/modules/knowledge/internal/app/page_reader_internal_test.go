// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"reflect"
	"slices"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/knowledge/internal/domain"
	"go.tbhb.dev/afakt/internal/modules/knowledge/internal/domain/kbquery"
	"go.tbhb.dev/afakt/internal/modules/knowledge/internal/domain/lint"
)

func pageAt(t *testing.T, corpus *domain.Corpus, name string) *domain.Page {
	t.Helper()

	if corpus != nil {
		if page := corpus.At(name); page != nil {
			return page
		}
	}

	t.Fatalf("no page %s", name)

	return new(domain.Page)
}

func TestLoad(t *testing.T) {
	t.Parallel()

	sources := onDisk(withSchemas(map[string]string{
		source:                         linkToGone,
		docs + "bad.md":                "invalid",
		"docs/src/records/config.yaml": "Not a page",
	}))

	schemas := textSchemas{func(page *domain.Page) []lint.Failure {
		if page.Unreadable != "" {
			t.Error("checked an unreadable page against the schemas")
		}

		return nil
	}}

	report, now, err := NewReader(sources, jsonParsers{}, schemas).
		Load(t.Context(), "", "", nil, nil)
	if err != nil || report.Pages != 2 {
		t.Fatalf("%d pages, %v", report.Pages, err)
	}

	checkPagesByRule(t, report, map[lint.Name]string{
		brokenLink: source, unreadable: docs + "bad.md",
	})

	if pageAt(t, now, docs+"bad.md").Unreadable == "" {
		t.Error("the page counts as readable")
	}
}

// The rules take no context, so nobody else notices an interruption while they run.
func TestCancelledDuringCheck(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	schemas := textSchemas{func(*domain.Page) []lint.Failure {
		cancel()

		return nil
	}}
	sources := onDisk(withSchemas(map[string]string{source: "{}"}))

	_, _, err := NewReader(sources, jsonParsers{}, schemas).Load(ctx, "", "", nil, nil)
	if !errors.Is(err, context.Canceled) {
		t.Errorf("got %v", err)
	}
}

// interrupted cancels a command that starts to parse.
type interrupted struct{ cancel context.CancelFunc }

//nolint:ireturn // The fake returns the interface that the reader asks for.
func (i interrupted) NewParser() Parser {
	i.cancel()

	return jsonParsers{}
}

// Without texts.json, nothing else is left to read after the pages.
func TestCancelledDuringParse(t *testing.T) {
	t.Parallel()

	files := withSchemas(map[string]string{source: "{}"})
	sources := onDisk(files)
	sources.views[domain.ViewSpec{Root: "/", Commit: headCommit, Kind: domain.CommitView}] = files

	ctx, cancel := context.WithCancel(t.Context())
	_, query := NewReader(sources, interrupted{cancel}, textSchemas{fits}).Query(ctx, "", "", nil)

	ctx, cancel = context.WithCancel(t.Context())
	_, assemble := NewReader(sources, interrupted{cancel}, textSchemas{fits}).
		Assemble(ctx, "", "HEAD", nil, nil)

	if !errors.Is(query, context.Canceled) || !errors.Is(assemble, context.Canceled) {
		t.Errorf("query: got %v, assemble: got %v", query, assemble)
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
	sources.views[domain.ViewSpec{Root: "/", Commit: "", Kind: domain.DirectoryView}] = files

	for _, tree := range []string{"", "/"} {
		_, now, err = reader(sources).Load(t.Context(), "", tree, nil, nil)
		if now != nil || !errors.Is(err, errNoPages) {
			t.Errorf("load %q: %v", tree, err)
		}

		_, err = reader(sources).Query(t.Context(), "", tree, nil)
		if !errors.Is(err, errNoPages) {
			t.Errorf("query %q: %v", tree, err)
		}
	}
}

func TestAbsentPage(t *testing.T) {
	t.Parallel()

	sources := onDisk(withSchemas(map[string]string{source: "{}", readme: ""}))

	for _, name := range []string{docs + "gone.md", readme} {
		_, now, err := reader(sources).Load(t.Context(), "", "", []string{name}, nil)
		if now != nil || !errors.Is(err, errMissingPage) {
			t.Errorf("%s: got %v", name, err)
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

	schemas := textSchemas{func(*domain.Page) []lint.Failure { return failureOf(badValue) }}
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

		// The mistake for the schema comes first on each page.
		if name == "all pages" && report.Findings[0].Rule != badValue {
			t.Errorf("starts with %s", report.Findings[0].Rule)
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
	sources.views[commitView()] = withSchemas(map[string]string{source: page})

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

// A commit from before the knowledge base covers nothing, and that's an answer.
func TestAssembleCommitWithoutPages(t *testing.T) {
	t.Parallel()

	sources := onDisk(nil)

	_, err := reader(sources).Assemble(t.Context(), "", "HEAD", nil, nil)
	if !errors.Is(err, errNoView) {
		t.Errorf("a commit that can't be opened: got %v", err)
	}

	sources.views[commitView()] = map[string]string{readme: ""}

	got, err := reader(sources).Assemble(t.Context(), "", "HEAD", []string{readme}, nil)
	if err != nil || got.Commit != headCommit || len(got.Binding)+len(got.Index) != 0 {
		t.Errorf("got %+v, %v", got, err)
	}
}

// noCommit has no revision that a command can name.
type noCommit struct{ *repository }

func (noCommit) ResolveCommit(context.Context, string, string) (string, error) {
	return "", errNoView
}

// A wrong path is the error, even if the revision is wrong too.
func TestAssemblePathBeforeCommit(t *testing.T) {
	t.Parallel()

	sources := noCommit{onDisk(nil)}

	_, err := reader(sources).Assemble(t.Context(), "", "unknown", []string{above}, nil)
	if !errors.Is(err, errOutside) {
		t.Errorf("got %v", err)
	}

	_, err = reader(sources).Assemble(t.Context(), "", "unknown", nil, nil)
	if !errors.Is(err, errNoView) {
		t.Errorf("unknown revision: got %v", err)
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
		sources.views[commitView()] = files

		err := row.run(reader(sources), row.inside)
		if err != nil {
			t.Errorf("%s: %v", name, err)
		}

		want := domain.Paths{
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
			Rule: nil,
		}},
		Read: 2, Unreadable: []string{docs + "bad.md"}, Unmatched: nil,
	}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, %v; want %+v", got, err, want)
	}
}

// watched records what a command lists and reads, and can't read the file locked.
type watched struct {
	*repository

	folders []string
	reads   [][]string
	locked  string
}

type watchedView struct {
	View

	sources *watched
}

//nolint:ireturn // The interface Sources asks for a View.
func (w *watched) Open(ctx context.Context, spec domain.ViewSpec) (View, error) {
	view, err := w.repository.Open(ctx, spec)

	return watchedView{View: view, sources: w}, err
}

func (v watchedView) List(ctx context.Context, prefix string) ([]string, error) {
	v.sources.folders = append(v.sources.folders, prefix)

	names, err := v.View.List(ctx, prefix)

	return names, errors.Join(err)
}

func (v watchedView) Read(ctx context.Context, names []string) (domain.Files, error) {
	v.sources.reads = append(v.sources.reads, names)
	if slices.Contains(names, v.sources.locked) {
		return domain.Files{Data: nil}, fs.ErrPermission
	}

	files, err := v.View.Read(ctx, names)

	return files, errors.Join(err)
}

// Each file that a query lists on disk costs a look at it, and most files of a
// checkout are outside the docs.
func TestQueryListsOnlyDocs(t *testing.T) {
	t.Parallel()

	files := withSchemas(map[string]string{source: "{}", readme: ""})
	sources := &watched{repository: onDisk(files), folders: nil, reads: nil, locked: ""}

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
	sources.views[commitView()] = withSchemas(map[string]string{
		source: `{"Data": {"x-afakt-relations": {"describes": ["../../../../README.md"]}}}`,
		readme: "",
	})

	got, err := reader(sources).Assemble(t.Context(), "", "HEAD", []string{source}, nil)
	if want := readme + " has no knowledge base page."; err != nil ||
		!slices.Contains(got.Gaps, want) {
		t.Errorf("gaps %q, %v; want %q", got.Gaps, err, want)
	}
}
