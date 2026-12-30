// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package domain_test

import (
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/modules/knowledge/internal/domain"
)

func TestPagePlace(t *testing.T) {
	t.Parallel()

	var page domain.Page

	page.Fields = map[string]domain.Span{
		tagsKey:        {Start: 1, End: 9},
		"tags[1]":      {Start: 4, End: 8},
		"owner":        {Start: 10, End: 30},
		"owner.name":   {Start: 17, End: 30},
		"links[0].url": {Start: 40, End: 50},
	}

	for _, row := range []struct {
		key  string
		want domain.Span
	}{
		{"owner.name", page.Fields["owner.name"]},
		{"owner.mail", page.Fields["owner"]},
		{"owner.name.first", page.Fields["owner.name"]},
		{"tags[1]", page.Fields["tags[1]"]},
		{"tags[2]", page.Fields[tagsKey]},
		{"tags[1].label", page.Fields["tags[1]"]},
		{titleKey, domain.Span{Start: 0, End: 0}},
		{"links[1].url", domain.Span{Start: 0, End: 0}},
	} {
		if got := page.Place(row.key); got != row.want {
			t.Errorf("place %q: got %v, want %v", row.key, got, row.want)
		}
	}
}

//nolint:exhaustruct_v5 // Tests set only the fields under inspection.
func TestCorpus(t *testing.T) {
	t.Parallel()

	const (
		identifier = "one"
		statusKey  = "x-afakt-guide-status"
	)

	first := &domain.Page{
		Path: "a.md",
		Kind: domain.Kind{StatusKey: statusKey},
		Data: map[string]any{
			"x-afakt-id": identifier,
			typeKey:      "Guide",
			statusKey:    domain.WIP,
		},
	}
	second := &domain.Page{
		Path: "b.md",
		Data: map[string]any{"x-afakt-id": identifier, typeKey: 3, "status": domain.WIP},
	}
	corpus := domain.Corpus{Pages: []*domain.Page{first, second}}

	if first.ID() != identifier || first.Type() != "Guide" || first.Status() != domain.WIP {
		t.Error("metadata was not read")
	}

	if second.Type() != "" || second.Status() != "" {
		t.Error("missing or non-string metadata was not empty")
	}

	if corpus.At(second.Path) != second || corpus.At("missing.md") != nil {
		t.Error("path lookup failed")
	}

	if !slices.Equal(corpus.WithID(identifier), corpus.Pages) ||
		len(corpus.WithID("missing")) != 0 {
		t.Error("ID lookup failed")
	}
}

//nolint:exhaustruct_v5 // Tests set only the fields under inspection.
func TestPageDescriptions(t *testing.T) {
	t.Parallel()

	for _, row := range []struct {
		title, summary, tags   any
		wantTitle, wantSummary string
		wantTags               []string
	}{
		{nil, nil, nil, "", "", nil},
		{"Pear", "Green.", []any{"ripe", 3, "sweet"}, "Pear", "Green.", []string{"ripe", "sweet"}},
		{3, []any{"Green"}, "red", "", "", nil},
	} {
		page := &domain.Page{Data: map[string]any{
			titleKey: row.title, "description": row.summary, tagsKey: row.tags,
		}}
		if page.Title() != row.wantTitle || page.Description() != row.wantSummary ||
			!slices.Equal(page.Tags(), row.wantTags) {
			t.Errorf("%v: got %q, %q, %q", page.Data, page.Title(), page.Description(), page.Tags())
		}
	}
}

//nolint:exhaustruct_v5 // Tests set only the fields under inspection.
func TestPageRelations(t *testing.T) {
	t.Parallel()

	const (
		key     = "x-afakt-relations"
		peer    = "peer.md"
		address = "https://example.invalid/a/../b."
	)

	page := &domain.Page{Path: "a/b/page.md"}

	for link, want := range map[string]string{
		peer:            "a/b/peer.md",
		"../c/one.yaml": "a/c/one.yaml",
		".":             "a/b/index.md",
		"..":            "a/index.md",
		"../..":         "index.md",
		address:         address,
	} {
		if got := page.Target(link); got != want {
			t.Errorf("target %q: got %q, want %q", link, got, want)
		}
	}

	for _, row := range []struct {
		value any
		want  map[string][]string
	}{
		{nil, map[string][]string{}},
		{[]any{peer}, map[string][]string{}},
		{
			map[string]any{"near": []any{peer, 3, "..", address}, "far": peer},
			map[string][]string{"near": {"a/b/peer.md", "a/index.md", address}},
		},
	} {
		page.Data = map[string]any{key: row.value}
		if got := page.Relations(); !reflect.DeepEqual(got, row.want) {
			t.Errorf("%v: got %q, want %q", row.value, got, row.want)
		}
	}
}

func TestValues(t *testing.T) {
	t.Parallel()

	const key, child, nested, word = "key", "child", "key.child", "pear"

	for _, row := range []struct {
		key   string
		value any
		want  []string
	}{
		{key, word, []string{word}},
		{key, "", []string{""}},
		{key, 6, []string{"6"}},
		// YAML gives these for an integer that an int can't hold.
		{key, int64(-6), []string{"-6"}},
		{key, uint64(math.MaxUint64), []string{"18446744073709551615"}},
		{key, 6.15, []string{"6.15"}},
		{key, 1000000.0, []string{"1000000"}},
		{key, 1e-7, []string{"1e-7"}},
		{key, true, []string{"true"}},
		{key, nil, nil},
		{key, math.NaN(), []string{""}},
		{key, []any{"a", 2, nil, map[string]any{child: "b"}, []any{false}}, []string{"a", "2", "false"}},
		{key, map[string]any{child: "a"}, nil},
		{key, map[any]any{1: "a"}, nil},
		{nested, map[any]any{1: "a", child: "b"}, []string{"b"}},
		{nested, []any{map[string]any{child: "a"}, map[string]any{}, "b"}, []string{"a"}},
		{nested, map[string]any{child: "a", "other": "b"}, []string{"a"}},
		{nested, word, nil},
		{nested, 6, nil},
		{"other", word, nil},
	} {
		page := new(domain.Page)
		page.Data = map[string]any{key: row.value}

		if got := page.Values(row.key); !slices.Equal(got, row.want) {
			t.Errorf("%q in %v: got %q, want %q", row.key, row.value, got, row.want)
		}
	}
}

// The key of a value finds it, whatever mappings and lists it's in, and finds nothing
// beside it.
func TestValuesAtAnyDepth(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		const want = "wanted"

		var (
			value any = want
			names []string
		)

		for range rapid.IntRange(0, 6).Draw(run, "layers") {
			if rapid.Bool().Draw(run, "list") {
				other := rapid.SampledFrom([]any{nil, map[string]any{}, []any{}}).Draw(run, "other")
				value = []any{other, value}

				continue
			}

			name := rapid.SampledFrom([]string{"a", "b"}).Draw(run, "name")
			value = map[string]any{name: value, name + "-beside": "beside"}
			names = append([]string{name}, names...)
		}

		key := strings.Join(append([]string{"top"}, names...), ".")
		page := new(domain.Page)
		page.Data = map[string]any{"top": value, "next": "beside"}

		if got := page.Values(key); !slices.Equal(got, []string{want}) {
			run.Fatalf("%q in %v: got %q", key, page.Data, got)
		}

		if got := page.Values(key + ".a"); len(got) != 0 {
			run.Fatalf("below %q in %v: got %q", key, page.Data, got)
		}
	})
}

func TestIsRecord(t *testing.T) {
	t.Parallel()

	for _, row := range []struct {
		name string
		want bool
	}{
		{"docs/src/alarms/one.yaml", true},
		{"docs/src/events/one.yaml", true},
		{"docs/src/constraints/one.yaml", true},
		{"docs/src/needs/one.yaml", true},
		{"docs/src/requirements/team/deep/one.yaml", true},
		{"docs/src/rules/engineering/one.yaml", true},
		{"docs/src/systems/_one.yaml", true},
		{"docs/src/objects/one.yaml", true},
		{"docs/src/calls-to-action/one.yaml", true},
		{"docs/src/requirements-extra/one.yaml", false},
		{"docs/src/records/config.yaml", false},
		{"docs/src/systems/one.yml", false},
		{"docs/src/systems.yaml", false},
		{"docs/src/systems/../records/config.yaml", false},
		{"other/docs/src/systems/one.yaml", false},
	} {
		if domain.IsRecord(row.name) != row.want {
			t.Errorf("record %q: want %v", row.name, row.want)
		}
	}
}

// A page is found for a name exactly if it names that file or folder, a folder above
// it, or something below it.
func TestCodeKey(t *testing.T) {
	t.Parallel()

	// Names that start like one another, so that a prefix of the text isn't enough.
	parts := rapid.SliceOfN(rapid.SampledFrom([]string{"a", "ab", "a-b"}), 1, 3)

	rapid.Check(t, func(run *rapid.T) {
		entry := parts.Draw(run, "entry")
		// Also the entry itself and its neighbors, which chance seldom draws.
		name := rapid.OneOf(
			parts, rapid.Just(entry), rapid.Just(entry[:max(1, len(entry)-1)]),
			rapid.Just(append(slices.Clone(entry), "a")),
		).Draw(run, "name")
		listed, folder := strings.Join(entry, "/"), rapid.Bool().Draw(run, "folder")
		key := "x-afakt-paths"
		value := []any{listed}
		covered := len(name) <= len(entry) && slices.Equal(name, entry[:len(name)])

		switch {
		case folder:
			listed += "/"
			value = []any{listed}
			covered = covered || len(name) > len(entry) && slices.Equal(name[:len(entry)], entry)
		case rapid.Bool().Draw(run, "code"):
			key = "x-afakt-code"
			value = []any{map[string]any{"names": nil}, map[string]any{"file": listed}}
		}

		if !covered {
			key, listed = "", ""
		}

		asked := strings.Join(name, "/") + rapid.SampledFrom([]string{"", "/"}).Draw(run, "slash")
		page := new(domain.Page)
		page.Data = map[string]any{"x-afakt-paths": value, "x-afakt-code": value}

		if got, at := page.CodeKey(asked); got != key || at != listed {
			run.Fatalf("%q under %v: got %q at %q, want %q at %q",
				asked, value, got, at, key, listed)
		}
	})
}

func TestHasFile(t *testing.T) {
	t.Parallel()

	corpus := domain.Corpus{Pages: nil, SitePages: nil, Files: []string{"a-b/c.go", "a/b.go"}}

	for name, want := range map[string]bool{
		"a/b.go": true, "a/": true, "a": false, "a/b/": false, "0/": false, "b/": false,
	} {
		if got := corpus.HasFile(name); got != want {
			t.Errorf("%q: got %t", name, got)
		}
	}
}

func TestIsCandidate(t *testing.T) {
	t.Parallel()

	const pages = "docs/src/content/docs/"

	for name, want := range map[string]bool{
		"docs/src/rules/a.yaml": true, pages + "a.md": true, pages + "deep/a.mdx": true,
		pages + "_a.md": false, pages + "a.yaml": false, "docs/src/a.md": false,
	} {
		if got := domain.IsCandidate(name); got != want {
			t.Errorf("%q: got %t", name, got)
		}
	}
}

func TestSitePage(t *testing.T) {
	t.Parallel()

	for name, want := range map[string]string{
		"docs/src/pages/a/[id].astro": "a/[id].astro", "docs/src/pages/a.ts": "", "a.astro": "",
	} {
		if got, ok := domain.SitePage(name); ok != (want != "") || ok && got != want {
			t.Errorf("%q: got %q, %t", name, got, ok)
		}
	}
}
