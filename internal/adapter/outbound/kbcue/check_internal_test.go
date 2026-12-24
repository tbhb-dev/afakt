// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package kbcue

import (
	"encoding/json"
	"path"
	"reflect"
	"slices"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/domain/kb"
	"go.tbhb.dev/afakt/internal/domain/kblint"
)

const (
	indexType    = "Index"
	pagePath     = "a.md"
	commonStatus = "status"
)

type checkFixture struct {
	Name string   `json:"name"`
	Page *kb.Page `json:"page"`
	Want []string `json:"want"`
}

func checkCases(tb testing.TB) []checkFixture {
	tb.Helper()

	var cases []checkFixture

	//nolint:musttag // The fixtures spell the fields of kb.Page as Go does.
	err := json.Unmarshal(mustRead(tb, "testdata/check.json"), &cases)
	if err != nil {
		tb.Fatal(err)
	}

	return cases
}

func pageOf(name, pageType string) *kb.Page {
	page := new(kb.Page)
	page.Path, page.Data = name, map[string]any{"type": pageType}

	return page
}

func failedKeys(failures []kblint.Failure) []string {
	keys := make([]string, 0, len(failures))
	for _, failure := range failures {
		keys = append(keys, failure.Key)
	}

	slices.Sort(keys)

	return keys
}

func TestCheck(t *testing.T) {
	t.Parallel()

	schema := compileRepo(t, exampleSource(t))
	untouched := checkCases(t)

	for index, row := range checkCases(t) {
		failures := schema.Check(row.Page)
		if !slices.Equal(failedKeys(failures), row.Want) {
			t.Errorf("%s: got %+v, want keys %v", row.Name, failures, row.Want)
		}

		for _, failure := range failures {
			if failure.Page != row.Page.Path || failure.Message == "" {
				t.Errorf("%s: incomplete failure %+v", row.Name, failure)
			}
		}

		if schema.Kind(row.Page); !reflect.DeepEqual(row.Page, untouched[index].Page) {
			t.Errorf("%s: the page changed to %+v", row.Name, row.Page)
		}
	}
}

func TestCheckRecordInEachFolder(t *testing.T) {
	t.Parallel()

	schema := compileRepo(t, exampleSource(t))

	for _, row := range checkCases(t) {
		if path.Ext(row.Page.Path) != ".yaml" || len(row.Want) > 0 {
			continue
		}

		own := strings.Split(row.Page.Path, "/")[2]

		for _, folder := range schema.RecordFolders() {
			row.Page.Path = "docs/src/" + folder + "/a.yaml"
			keys := failedKeys(schema.Check(row.Page))

			if folder == own && len(keys) > 0 ||
				folder != own && !slices.Contains(keys, "records."+folder+".type") {
				t.Errorf("%s in %s: failed keys %v", row.Name, folder, keys)
			}
		}
	}
}

func TestSelected(t *testing.T) {
	t.Parallel()

	schema := compileRepo(t, nil)

	for name, entry := range schema.pages {
		got := schema.selected(pageOf(pagePath, name)).Path().String()
		if got != entry.Path().String() || !strings.HasPrefix(got, "pages.") {
			t.Errorf("type %s selects %q", name, got)
		}
	}

	for name := range schema.declared {
		_, specialized := schema.pages[name]

		got := schema.selected(pageOf(pagePath, name)).Path().String()
		if !specialized && got != "generic" {
			t.Errorf("type %s selects %q, want generic", name, got)
		}
	}
}

func TestEvaluateKeepsEvidence(t *testing.T) {
	t.Parallel()

	result := compileRepo(t, nil).evaluate(pageOf(pagePath, indexType))

	input, err := result.input.MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}

	const want = `{"frontmatter":{"type":"Index"},"outline":{"headings":[],"preamble":[]}}`
	if string(input) != want || result.selected.Path().String() != "pages.Index" {
		t.Errorf("input %s for %s, want %s", input, result.selected.Path(), want)
	}

	paths := make([]string, 0, len(result.errs))
	for _, err := range result.errs {
		paths = append(paths, strings.Join(err.Path(), "/"))
	}

	if !slices.Contains(paths, "pages/Index/frontmatter/title") {
		t.Errorf("error paths %q lack the missing title", paths)
	}
}

func TestKind(t *testing.T) {
	t.Parallel()

	schema := compileRepo(t, exampleSource(t))

	for _, row := range []struct{ path, pageType, want string }{
		{pagePath, indexType, commonStatus},
		{pagePath, "Overview", commonStatus},
		{pagePath, "Threat", commonStatus},
		{pagePath, "Fault", "x-afakt-fault-status"},
		{pagePath, "Term Alias", "x-afakt-term-alias-status"},
		{pagePath, "RFC", "x-afakt-rfc-status"},
		{pagePath, "RFC Page", ""},
		{pagePath, "Essay", ""},
		{"docs/src/requirements/a/b.yaml", "Requirement", "x-afakt-requirement-status"},
		{"docs/src/rules/a/b.yaml", "Rules", "x-afakt-rules-status"},
		{"docs/src/example/a.yaml", "Example", "x-afakt-example-status"},
		{"docs/src/unknown/a.yaml", "Example", ""},
	} {
		if got := schema.Kind(pageOf(row.path, row.pageType)).StatusKey; got != row.want {
			t.Errorf("%s of type %s: got %q, want %q", row.path, row.pageType, got, row.want)
		}
	}
}

func FuzzCheck(f *testing.F) {
	schema := compileRepo(f, exampleSource(f))

	for _, row := range checkCases(f) {
		data, err := json.Marshal(row.Page.Data)
		if err != nil {
			f.Fatal(err)
		}

		f.Add(row.Page.Path, data, "list")
	}

	f.Add(pagePath, []byte(`{"type": ["Index"], "title": {"\u0000": null}}`), "\xff")
	f.Fuzz(func(t *testing.T, name string, data []byte, block string) {
		page := pageOf(name, "")
		page.Outline.Preamble = []string{block}

		if json.Unmarshal(data, &page.Data) != nil {
			return
		}

		keys := failedKeys(schema.Check(page))
		if !schema.selected(page).Exists() && !slices.Equal(keys, []string{typeKey}) {
			t.Fatalf("no schema, but failed keys %q", keys)
		}
	})
}
