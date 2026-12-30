// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package kbcue

import (
	"encoding/json"
	"fmt"
	"path"
	"reflect"
	"slices"
	"strings"
	"testing"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/cuecontext"

	"go.tbhb.dev/afakt/internal/modules/knowledge/internal/domain"
	"go.tbhb.dev/afakt/internal/modules/knowledge/internal/domain/lint"
)

const (
	indexType    = "Index"
	pagePath     = "a.md"
	commonStatus = "status"
)

type checkFixture struct {
	Name string       `json:"name"`
	Page *domain.Page `json:"page"`
	Want []string     `json:"want"`
}

func checkCases(tb testing.TB) []checkFixture {
	tb.Helper()

	cases := make([]checkFixture, 0)
	file := cuecontext.New().CompileBytes(mustRead(tb, "testdata/check.cue"))

	err := file.LookupPath(cue.ParsePath("cases")).Decode(&cases)
	if err != nil {
		tb.Fatal(err)
	}

	return cases
}

// findings checks and formats the findings of a page, as the runner would report them.
func findings(tb testing.TB, schema *Schema, page domain.Page) []string {
	tb.Helper()

	page.Kind = schema.Kind(&page)

	set, failures := ruleSet(tb), schema.Check(&page)
	lines := make([]string, 0, len(failures))

	for _, item := range failures {
		rule, ok := set.Get(item.Rule)
		if !ok || rule.Scope() != lint.SchemaScope || item.At.End < 1 || item.Page != page.Path {
			tb.Fatalf("incomplete finding %+v", item)
		}

		shown := item.Allowed[:min(6, len(item.Allowed))]
		lines = append(lines, fmt.Sprintf("%s %s %d-%d %s: %s %q", rule.LevelOn(&page),
			item.Rule, item.At.Start, item.At.End, item.Key, item.Message, shown))
	}

	slices.Sort(lines)

	return lines
}

func pageOf(name, pageType string) *domain.Page {
	page := new(domain.Page)
	page.Path, page.Data = name, map[string]any{"type": pageType}

	return page
}

func failedKeys(failures []lint.Failure) []string {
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
		if got := findings(t, schema, *row.Page); !slices.Equal(got, row.Want) {
			t.Errorf("%s:\ngot  %q\nwant %q", row.Name, got, row.Want)
		}

		if schema.Kind(row.Page); !reflect.DeepEqual(row.Page, untouched[index].Page) {
			t.Errorf("%s: the page changed to %+v", row.Name, row.Page)
		}
	}

	checkEveryRuleHasCase(t, untouched)

	page := pageOf(pagePath, "Overview")
	page.Data["x"] = []any{
		map[string]any{"a.b": 1, "y": map[any]any{1: "CUE has no text for this key"}},
	}
	page.Fields = map[string]domain.Span{
		"x[0].a.b": {Start: 1, End: 2},
		"x[0].y":   {Start: 5, End: 9},
	}

	const want = "error page.bad-value 5-9 x[0].y: x[0].y has a key that isn't text. Put quotes around it. []"
	if got := findings(t, schema, *page); !slices.Equal(got, []string{want}) {
		t.Errorf("key that isn't text: got %q, want %q", got, want)
	}
}

// Each schema rule needs a page that breaks it, and one of the same type that is fine.
// The type is what's wrong where no schema covers it, so any good page will do there.
func checkEveryRuleHasCase(t *testing.T, cases []checkFixture) {
	t.Helper()

	good := make(map[any]bool)
	for _, row := range cases {
		good[row.Page.Data["type"]] = good[row.Page.Data["type"]] || len(row.Want) == 0
	}

	for _, rule := range ruleSet(t).All() {
		if rule.Scope() == lint.SchemaScope &&
			!slices.ContainsFunc(cases, func(row checkFixture) bool {
				return slices.ContainsFunc(row.Want, func(line string) bool {
					return strings.Contains(line, " "+string(rule.Name)+" ")
				}) && (rule.Name == "page.unknown-type" || good[row.Page.Data["type"]])
			}) {
			t.Errorf("no case breaks %s", rule.Name)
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

		for folder := range schema.records {
			row.Page.Path = "docs/src/" + folder + "/a.yaml"
			keys := failedKeys(schema.Check(row.Page))

			if folder == own && len(keys) > 0 ||
				folder != own && !slices.Contains(keys, typeKey) {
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

	f.Add("docs/src/needs/a.yaml", []byte("null"), "")
	f.Add(pagePath, []byte(`{"type": ["Index"], "title": {"\u0000": null}}`), "\xff")
	f.Fuzz(func(t *testing.T, name string, data []byte, block string) {
		page := pageOf(name, "")
		page.Outline.Preamble = []string{block}
		page.Outline.Headings = make([]domain.OutlineHeading, len(block)%3)

		if json.Unmarshal(data, &page.Data) != nil {
			return
		}

		keys := failedKeys(schema.Check(page))
		if !schema.selected(page).Exists() && !slices.Equal(keys, []string{typeKey}) {
			t.Fatalf("no schema, but failed keys %q", keys)
		}

		if len(findings(t, schema, *page)) == 0 && len(schema.evaluate(page).errs) > 0 {
			t.Fatal("errors without a finding")
		}
	})
}
