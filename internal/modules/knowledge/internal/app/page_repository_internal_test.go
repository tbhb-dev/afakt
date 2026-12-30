// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"context"
	"encoding/json"
	"errors"
	"path"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/knowledge/internal/domain"
	"go.tbhb.dev/afakt/internal/modules/knowledge/internal/domain/lint"
)

const (
	docs       = "docs/src/content/docs/"
	source     = docs + "source.md"
	schemaFile = "docs/cue/schema.cue"
	sharedCUE  = "rules/docs/schemas/docs.cue"
	sharedJSON = "rules/docs/schemas/frontmatter.schema.json"
	readme     = "README.md"
	unreadable = "page.unreadable"
	badValue   = "page.bad-value"
	brokenLink = "link.broken"
	linkToGone = `{"Links": [{"Target": "gone.md", "At": {"Start": 1}}]}`
	headCommit = "c0ffee"
)

var errNoView = errors.New("no such view")

// repository has one view of each kind and commit. It takes every name as a path
// from its root, and records what it was asked.
type repository struct {
	Sources

	views map[domain.ViewSpec]map[string]string
	asked []domain.Paths
}

// onDisk is a repository with files on disk that Git tracks.
func onDisk(files map[string]string) *repository {
	return &repository{Sources: nil, asked: nil, views: map[domain.ViewSpec]map[string]string{
		{Root: "/", Commit: "", Kind: domain.WorktreeView}: files,
	}}
}

func commitView() domain.ViewSpec {
	return domain.ViewSpec{Root: "/", Commit: headCommit, Kind: domain.CommitView}
}

func (*repository) Root(_ context.Context, dir, tree string) (string, error) {
	switch {
	case tree == "":
		return "/", nil
	case path.IsAbs(tree):
		return tree, nil
	default:
		return path.Join(dir, tree), nil
	}
}

func (r *repository) Relative(_ context.Context, paths domain.Paths) ([]string, error) {
	r.asked = append(r.asked, paths)

	for _, name := range paths.Names {
		if strings.HasPrefix(name, "../") {
			return nil, errOutside
		}
	}

	return paths.Names, nil
}

func (r *repository) HasFolder(_, name string) bool {
	for file := range r.views[domain.ViewSpec{Root: "/", Commit: "", Kind: domain.WorktreeView}] {
		if strings.HasPrefix(file, name+"/") {
			return true
		}
	}

	return false
}

func (*repository) ResolveCommit(context.Context, string, string) (string, error) {
	return headCommit, nil
}

//nolint:ireturn // The interface Sources asks for a View.
func (r *repository) Open(_ context.Context, spec domain.ViewSpec) (View, error) {
	files, ok := r.views[spec]
	if !ok {
		return nil, errNoView
	}

	view := memoryView{files: make(map[string][]byte), locked: ""}
	for name, text := range files {
		view.files[name] = []byte(text)
	}

	return view, nil
}

// withSchemas adds the least that a view with pages needs. The text of the first
// file is the key of a page's status.
func withSchemas(files map[string]string) map[string]string {
	files[schemaFile], files[sharedCUE], files[sharedJSON] = "status", "", ""

	return files
}

// jsonParsers reads a page that is written as JSON.
type jsonParsers struct{}

//nolint:ireturn // The fake returns the interface that the reader asks for.
func (jsonParsers) NewParser() Parser { return jsonParsers{} }

func (jsonParsers) Parse(name string, data []byte) *domain.Page {
	page := new(domain.Page)

	err := json.Unmarshal(data, page) //nolint:musttag // The fields have their Go names.
	if err != nil {
		page.Unreadable = err.Error()
	}

	page.Path, page.Source = name, data

	return page
}

// textSchemas takes the key of the status from the text of the schema file.
type textSchemas struct{ schemaFunc }

type textSchema struct {
	schemaFunc

	key string
}

//nolint:ireturn // A fake compiler returns what the interface Schemas promises.
func (s textSchemas) Compile(files domain.Files, _ *lint.Set) (Schema, error) {
	return textSchema{schemaFunc: s.schemaFunc, key: string(files.Data[schemaFile])}, nil
}

func (s textSchema) Kind(*domain.Page) domain.Kind { return domain.Kind{StatusKey: s.key} }

func fits(*domain.Page) []lint.Failure { return nil }

func reader(sources Sources) *Reader {
	return NewReader(sources, jsonParsers{}, textSchemas{fits})
}

// pagesByRule lists the pages of a report's findings in their order.
func pagesByRule(report lint.Report) map[lint.Name][]string {
	pages := make(map[lint.Name][]string)
	for _, finding := range report.Findings {
		pages[finding.Rule] = append(pages[finding.Rule], finding.Page)
	}

	return pages
}

func checkPagesByRule(t *testing.T, report lint.Report, want map[lint.Name]string) {
	t.Helper()

	got := pagesByRule(report)
	for rule, page := range want {
		if len(got[rule]) != 1 || got[rule][0] != page {
			t.Errorf("%s: got %q, want %s", rule, got[rule], page)
		}
	}

	if len(got) != len(want) {
		t.Errorf("got %v, want %v", got, want)
	}
}
