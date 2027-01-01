// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package rules_test

import (
	"maps"
	"reflect"
	"slices"
	"testing"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/domain/kb"
	"go.tbhb.dev/afakt/internal/domain/kblint"
	"go.tbhb.dev/afakt/internal/domain/kblint/rules"
)

//nolint:exhaustruct_v5 // The fixtures supply only citation and registry evidence.
func citationFixture(ids []string) ([]*kb.Page, []*kb.Page, map[string]kblint.Related) {
	current, retired, unknown := ids[:2], ids[2:4], ids[4:]
	topic := func(name, status string, active, history any) *kb.Page {
		return &kb.Page{
			Path: "docs/src/rules/" + name + ".yaml",
			Kind: kb.Kind{StatusKey: rulesStatusKey},
			Data: map[string]any{
				typeKey: rulesType, rulesStatusKey: status,
				"x-afakt-rules": active, "x-afakt-retired-rules": history,
			},
			Fields: map[string]kb.Span{"x-afakt-retired-rules[1]": {Start: 20, End: 28}},
		}
	}
	active := topic("active", "approved", map[string]any{
		current[0]: map[string]any{}, current[1]: map[string]any{}, retired[0]: map[string]any{},
	}, []any{retired[1]})
	history := topic("a-history", "retired", map[string]any{unknown[0]: map[string]any{}},
		[]any{false, retired[0]})
	duplicate := topic("z-history", "retired", nil, []any{retired[0]})
	bad := topic("bad", "draft", "invalid rule map", "invalid retirement list")
	unreadable := topic("unreadable", "approved", nil, []any{current[0]})
	unreadable.Unreadable = "invalid YAML"
	other := topic("other", "approved", nil, []any{current[0]})
	other.Data["type"] = requirementType
	guide := topic("guide", "approved", nil, []any{current[1]})
	guide.Path = "docs/src/content/docs/guide.md"
	related := map[string]kblint.Related{
		retired[0]: {
			Page: history.Path,
			At:   history.Place("x-afakt-retired-rules[1]"),
			Note: "Retired here",
		},
		retired[1]: {
			Page: active.Path,
			At:   active.Place("x-afakt-retired-rules[0]"),
			Note: "Retired here",
		},
	}

	return []*kb.Page{active, history, duplicate, bad, unreadable, other, guide},
		[]*kb.Page{guide, active}, related
}

//nolint:exhaustruct_v5 // The fixtures supply only citation and registry evidence.
func TestCitationRegistry(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		ids := rapid.SliceOfNDistinct(
			rapid.StringMatching(`[a-z]{1,6}-0[0-9]{2}`),
			6, 12, func(ruleID string) string { return ruleID },
		).Draw(run, "IDs")
		current := ids[:2]
		pages, citing, related := citationFixture(ids)
		wants := make(map[*kb.Page][]kblint.Problem)

		for _, page := range citing {
			sample := append(append([]string{}, ids...), ids[2])
			order := rapid.Permutation(sample).Draw(run, page.Path)

			for index, ruleID := range order {
				at := kb.Span{Start: 32 * index, End: 32*index + len(ruleID)}
				page.Citations = append(
					page.Citations, kb.Citation{ID: ruleID, At: at, Key: "description"},
				)
				want := kblint.Problem{At: at, Key: "description", Got: ruleID}

				switch place, found := related[ruleID]; {
				case found:
					want.Message = "Rule " + ruleID + " is retired."
					want.Related = []kblint.Related{place}
				case ruleID != current[0] && ruleID != current[1]:
					want.Message = "No readable rule file defines " + ruleID + "."
				default:
					continue
				}

				wants[page] = append(wants[page], want)
			}
		}

		corpus := &kb.Corpus{Pages: rapid.Permutation(pages).Draw(run, "topics")}
		for _, page := range corpus.Pages {
			got := corpusProblems(t, "rule.invalid-citation", page, corpus)
			if !reflect.DeepEqual(got, wants[page]) {
				run.Fatalf("%s: got %+v, want %+v", page.Path, got, wants[page])
			}
		}
	})
}

//nolint:exhaustruct_v5 // The fixtures supply only citation and registry evidence.
func TestCitationNames(t *testing.T) {
	t.Parallel()

	active := &kb.Page{
		Path: "docs/src/rules/go.yaml",
		Kind: kb.Kind{StatusKey: rulesStatusKey},
		Data: map[string]any{
			typeKey: rulesType, rulesStatusKey: "approved",
			"x-afakt-rules": map[string]any{
				"go-001": map[string]any{}, "invalid": map[string]any{},
			},
		},
	}
	retired := &kb.Page{
		Path: "docs/src/rules/old.yaml",
		Kind: kb.Kind{StatusKey: rulesStatusKey},
		Data: map[string]any{
			typeKey: rulesType, rulesStatusKey: "retired",
			"x-afakt-retired-rules": []any{"old-001"},
		},
	}
	ids := []string{
		sha256Name, "aes-256", "xterm-256", "go-tesing-003",
		"go-109", "old-109", "sha-056", "nohyphen",
	}
	guide := &kb.Page{Path: "docs/src/content/docs/guide.md"}

	for index, ruleID := range ids {
		guide.Citations = append(guide.Citations, kb.Citation{
			ID: ruleID, At: kb.Span{Start: 20 * index, End: 20*index + len(ruleID)}, InCode: true,
		})
	}

	links := []string{"go-tesing-103", sha256Name}
	for offset, ruleID := range links {
		index := len(ids) + offset
		guide.Citations = append(guide.Citations, kb.Citation{
			ID: ruleID, At: kb.Span{Start: 20 * index, End: 20*index + len(ruleID)}, InCode: false,
		})
	}

	got := problems(t, "rule.invalid-citation", guide, active, retired)
	wantIDs := []string{
		"go-tesing-003", "go-109", "old-109", "sha-056", "go-tesing-103", sha256Name,
	}

	gotIDs := make([]string, 0, len(got))

	for _, problem := range got {
		if problem.Message != "No readable rule file defines "+problem.Got+"." {
			t.Errorf("unexpected message: %+v", problem)
		}

		gotIDs = append(gotIDs, problem.Got)
	}

	if !reflect.DeepEqual(gotIDs, wantIDs) {
		t.Fatalf("got %+v, want IDs %v", got, wantIDs)
	}
}

const (
	root             = "docs/src/content/docs/"
	permanentID      = "one"
	idKey            = "x-afakt-id"
	typeKey          = "type"
	rulesStatusKey   = "x-afakt-rules-status"
	rulesType        = "Rules"
	requirementType  = "Requirement"
	architectureType = "Architecture"
	sha256Name       = "sha-256"
	missingMarkdown  = "missing.md"
	missingMDX       = "missing.mdx"
)

func problems(t *testing.T, name kblint.Name, page *kb.Page, peers ...*kb.Page) []kblint.Problem {
	t.Helper()

	corpus := &kb.Corpus{Pages: append(peers, page), SitePages: nil, Files: nil}
	corpus.Hold(kb.Files{Data: map[string][]byte{"code.go": nil}})

	return corpusProblems(t, name, page, corpus)
}

func corpusProblems(
	t *testing.T,
	name kblint.Name,
	page *kb.Page,
	corpus *kb.Corpus,
) []kblint.Problem {
	t.Helper()

	set, err := kblint.NewSet(rules.All()...)
	if err != nil || set == nil {
		t.Fatal(err)

		return nil
	}

	rule, found := set.Get(name)
	if !found || rule.Level != kblint.Error {
		t.Fatalf("missing error rule %s", name)
	}

	check, ok := rule.Check.(kblint.CorpusCheck)
	if !ok {
		t.Fatal("expected corpus check")
	}

	var result []kblint.Problem

	check(
		page,
		corpus,
		func(p kblint.Problem) { result = append(result, p) },
	)

	return result
}

//nolint:exhaustruct_v5 // These fixtures contain only the metadata under inspection.
func TestDuplicateID(t *testing.T) {
	t.Parallel()

	first := &kb.Page{
		Path:   "a.md",
		Data:   map[string]any{idKey: permanentID},
		Fields: map[string]kb.Span{idKey: {Start: 4, End: 8}},
	}
	second := &kb.Page{
		Path:   "b.md",
		Data:   first.Data,
		Fields: map[string]kb.Span{idKey: {Start: 9, End: 13}},
	}
	third := &kb.Page{Path: "c.md", Data: first.Data}
	other := &kb.Page{Path: "d.md", Data: map[string]any{idKey: "two"}}
	legacy := &kb.Page{Path: "e.md", Data: map[string]any{"id": permanentID}}
	unnamed := &kb.Page{Path: "f.md"}
	got := problems(t, "id.duplicate", second, first, third, other, legacy, unnamed)

	want := []kblint.Problem{
		{
			At:      second.Place(idKey),
			Key:     idKey,
			Got:     permanentID,
			Message: "ID also declared in a.md.",
			Related: []kblint.Related{
				{Page: first.Path, At: first.Place(idKey), Note: "Duplicate declaration"},
			},
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("duplicate evidence: %+v", got)
	}

	if got := problems(t, "id.duplicate", third, first, second); len(got) != 2 {
		t.Fatalf("three-way duplicate: %+v", got)
	}

	for _, page := range []*kb.Page{first, other, legacy, unnamed} {
		if got := problems(t, "id.duplicate", page, second, third, legacy, unnamed); len(got) != 0 {
			t.Fatalf("%s: %+v", page.Path, got)
		}
	}
}

//nolint:exhaustruct_v5 // The fixtures contain paths and links only.
func TestBrokenLink(t *testing.T) {
	t.Parallel()

	page := &kb.Page{Path: root + "guide/source.md"}
	corpus := &kb.Corpus{
		Pages: []*kb.Page{
			page,
			{Path: root + "index.md"},
			{Path: root + "guide/index.mdx"},
			{Path: root + "guide/read(me).md"},
			{Path: root + "guide/what?#.md"},
			{Path: root + "guide/file.yaml"},
			{Path: root + "guide/redirect.mdx", Data: map[string]any{"slug": "custom"}},
			{Path: "README.md"},
		},
		SitePages: []string{"status.astro", "records/[id].astro"},
	}

	for _, row := range []struct {
		target string
		broken bool
	}{
		{missingMarkdown, true},
		{missingMDX, true},
		{"missing.yaml", true},
		{"file.yaml", false},
		{"index.mdx?query#heading", false},
		{`read\(me\).md`, false},
		{"read%28me%29.md", false},
		{"what%3F%23.md", false},
		{"/guide/", false},
		{"/", false},
		{"/guide/read%28me%29/", false},
		{"/custom", false},
		{"/guide/redirect/", true},
		{"/absent.1/", true},
		{"/absent", true},
		{"/status/", false},
		{"/status/details/", true},
		{"/status-extra/", true},
		{"/records/example/", false},
		{"/records-extra/example/", true},
		{"/example/", true},
		{"/records/", true},
		{"#unknown", false},
		{"missing.png", false},
		{"/image.svg", false},
		{"../../../../missing.md", false},
		{"//example.invalid/missing.md", false},
		{"mailto:missing.md", false},
		{"bad%zz.md", false},
	} {
		checkLink(t, page, corpus, row.target, row.broken)
	}
}

//nolint:exhaustruct_v5 // The fixtures contain paths and links only.
func TestRecordLinks(t *testing.T) {
	t.Parallel()

	page := &kb.Page{Path: root + "guide/source.md"}
	corpus := &kb.Corpus{
		Pages: []*kb.Page{page, {Path: "docs/src/requirements/team/one item.yaml"}},
	}

	for _, row := range []struct {
		target string
		broken bool
	}{
		{"../../../requirements/team/one%20item.yaml?query#fragment", false},
		{"../../../requirements/team/../team/lost.yaml#heading", true},
		{"../../../constraints/lost.yaml", true},
		{"../../../needs/lost.yaml", true},
		{"../../../systems/lost.yaml", true},
		{"../../../requirements-extra/lost.yaml", false},
		{"../../../records/config.yaml", false},
		{"../../../systems/lost.yml", false},
	} {
		checkLink(t, page, corpus, row.target, row.broken)
	}
}

func checkLink(t *testing.T, page *kb.Page, corpus *kb.Corpus, target string, broken bool) {
	t.Helper()

	page.Links = []kb.Link{{Target: target, At: kb.Span{Start: 2, End: 3}}}

	got := corpusProblems(t, "link.broken", page, corpus)
	if (len(got) != 0) != broken {
		t.Errorf("%s: %+v", target, got)
	} else if len(got) == 1 && (got[0].At != page.Links[0].At || got[0].Got != target) {
		t.Errorf("link evidence: %+v", got)
	}
}

//nolint:exhaustruct_v5 // The fixtures contain paths and links only.
func TestAstroSiteRoutes(t *testing.T) {
	t.Parallel()

	page := &kb.Page{Path: root + "guide/source.md"}

	for _, row := range []struct {
		sites  []string
		target string
		broken bool
	}{
		{[]string{"index.astro"}, "/", false},
		{[]string{"index.astro"}, "/absent/", true},
		{[]string{"about/index.astro"}, "/about/", false},
		{[]string{"about/index.astro"}, "/about/more/", true},
		{[]string{"[id].astro"}, "/", true},
		{[]string{"[id].astro"}, "/example/", false},
		{[]string{"systems/[id].astro"}, "/systems/", true},
		{[]string{"systems/[...id].astro"}, "/systems/", false},
		{[]string{"systems/[...id].astro"}, "/systems/worker/", false},
		{[]string{"faults/[...id].astro"}, "/other/", true},
		{[]string{"[...id].astro"}, "/", false},
	} {
		page.Links = []kb.Link{{Target: row.target, At: kb.Span{Start: 2, End: 3}}}
		siteCorpus := &kb.Corpus{Pages: []*kb.Page{page}, SitePages: row.sites}

		got := corpusProblems(t, "link.broken", page, siteCorpus)
		if (len(got) != 0) != row.broken {
			t.Errorf("%v %s: %+v", row.sites, row.target, got)
		}
	}
}

//nolint:exhaustruct_v5 // The fixtures contain relation metadata only.
func TestBrokenRelation(t *testing.T) {
	t.Parallel()

	const key = "x-afakt-relations"

	page := &kb.Page{Path: root + "guide/sub/source.md", Data: map[string]any{key: map[string]any{
		"z-last": []any{
			"absent.md",
			"present.yaml",
			3,
			nil,
			"https://example.invalid/page.md",
			"invalid.txt",
		},
		"a-first":   []any{".", "..", "../..", missingMDX},
		"malformed": missingMarkdown,
	}}, Fields: map[string]kb.Span{key + ".a-first[3]": {Start: 10, End: 20}}}
	peers := []*kb.Page{
		{Path: root + "guide/sub/index.md"},
		{Path: root + "guide/index.md"},
		{Path: root + "index.md"},
		{Path: root + "guide/sub/present.yaml"},
	}
	got := problems(t, "relation.broken", page, peers...)

	if len(got) != 2 || got[0].Key != key+".a-first[3]" || got[1].Key != key+".z-last[0]" ||
		got[0].At != page.Place(key+".a-first[3]") ||
		got[0].Got != missingMDX ||
		len(got[0].Related) != 1 ||
		got[0].Related[0].Page != root+"guide/sub/missing.mdx" {
		t.Fatalf("relation evidence: %+v", got)
	}

	page.Data[key] = []any{missingMarkdown}
	if got := problems(t, "relation.broken", page); len(got) != 0 {
		t.Fatalf("malformed relations: %+v", got)
	}
}

func TestMissingPath(t *testing.T) {
	t.Parallel()

	const file, gone = "here/a.go", "gone.go"

	page := new(kb.Page)
	page.Data = map[string]any{
		"x-afakt-paths": []any{"here/", file, "moved/", "here/b.go"},
		"x-afakt-code":  []any{map[string]any{fileKey: file}, map[string]any{fileKey: gone}},
	}
	corpus := &kb.Corpus{Pages: nil, SitePages: nil, Files: []string{file}}

	found := make([]string, 0, len(page.Paths()))
	for _, problem := range corpusProblems(t, "path.missing", page, corpus) {
		found = append(found, problem.Key+" "+problem.Got)
	}

	want := []string{
		"x-afakt-paths[2] moved/", "x-afakt-paths[3] here/b.go", "x-afakt-code[1].file " + gone,
	}
	if !reflect.DeepEqual(found, want) {
		t.Errorf("got %q", found)
	}
}

// Following superseded-by ends on every page, and reports the pages in a loop.
func TestReplacementLoop(t *testing.T) {
	t.Parallel()

	const one, two, end = "a.md", "b.md", "c.md"

	for name, row := range map[string]struct {
		replaced map[string][]any // By page: what replaces it.
		looping  []string
	}{
		"itself":         {map[string][]any{one: {one}}, []string{one}},
		"each other":     {map[string][]any{one: {two}, two: {one}}, []string{one, two}},
		"a loop further": {map[string][]any{one: {two}, two: {end}, end: {two}}, []string{two, end}},
		"no loop":        {map[string][]any{one: {two, end}, two: {end}, end: {"gone.md"}}, nil},
	} {
		corpus := new(kb.Corpus)

		for _, file := range []string{one, two, end} {
			page := new(kb.Page)
			page.Path, page.Data = file, map[string]any{
				"x-afakt-relations": map[string]any{"superseded-by": row.replaced[file]},
			}
			corpus.Pages = append(corpus.Pages, page)
		}

		var looping []string

		for _, page := range corpus.Pages {
			if len(corpusProblems(t, "relation.loop", page, corpus)) > 0 {
				looping = append(looping, page.Path)
			}
		}

		if !reflect.DeepEqual(looping, row.looping) {
			t.Errorf("%s: got %q", name, looping)
		}
	}
}

// Only the rules that find code that's gone are advice on a retired page.
func TestGoneRules(t *testing.T) {
	t.Parallel()

	var gone []kblint.Name

	for _, rule := range rules.All() {
		if rule.Gone {
			gone = append(gone, rule.Name)
		}
	}

	slices.Sort(gone)

	if want := []kblint.Name{nameMissing, "path.missing", testMissing}; !slices.Equal(gone, want) {
		t.Errorf("got %q", gone)
	}
}

// Each rule reports a page that breaks it, and not the page without that mistake.
// kbcue has the examples of the schema rules, and app/kb those of page.unreadable.
//
//nolint:exhaustruct_v5 // The examples have only what their rule reads.
func TestEveryRuleHasExample(t *testing.T) {
	t.Parallel()

	relation := func(name, target string) func(*kb.Page) {
		return func(page *kb.Page) {
			page.Data["x-afakt-relations"] = map[string]any{name: []any{target}}
		}
	}
	examples := map[kblint.Name]func(page *kb.Page){
		"id.duplicate": func(page *kb.Page) { page.Data[idKey] = permanentID },
		nameMissing: func(page *kb.Page) {
			page.Data[codeKey] = []any{map[string]any{fileKey: "code.go", namesKey: []any{"gone"}}}
		},
		testMissing:             func(page *kb.Page) { page.Data["test"] = "gone_test.go#TestA" },
		"link.broken":           func(page *kb.Page) { page.Links = []kb.Link{{Target: missingMarkdown}} },
		"path.missing":          func(page *kb.Page) { page.Data["x-afakt-paths"] = []any{"gone/"} },
		"relation.broken":       relation("part-of", missingMarkdown),
		"relation.loop":         relation("superseded-by", "page.md"),
		"relation.undeclared": func(page *kb.Page) {
			page.Data[typeKey], page.Links = architectureType, []kb.Link{{Target: "first.md"}}
		},
		"rule.invalid-citation": func(page *kb.Page) { page.Citations = []kb.Citation{{ID: "topic-001"}} },
	}

	for _, rule := range rules.All() {
		if rule.Scope() == kblint.SchemaScope || rule.Name == "page.unreadable" {
			continue
		}

		change, ok := examples[rule.Name]
		if !ok {
			t.Errorf("%s has no example", rule.Name)

			continue
		}

		delete(examples, rule.Name)

		page := &kb.Page{Path: root + "page.md", Data: map[string]any{idKey: "own"}}
		first := &kb.Page{Path: root + "first.md", Data: map[string]any{
			idKey: permanentID, typeKey: requirementType,
		}}

		before := problems(t, rule.Name, page, first)
		change(page)

		if after := problems(t, rule.Name, page, first); len(before) != 0 || len(after) != 1 {
			t.Errorf("%s: %+v before the mistake, %+v after", rule.Name, before, after)
		}
	}

	if len(examples) > 0 {
		t.Errorf("examples of unknown rules: %v", slices.Collect(maps.Keys(examples)))
	}
}
