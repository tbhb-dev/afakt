// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package kbquery_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"path"
	"slices"
	"strconv"
	"strings"
	"testing"

	"pgregory.net/rapid"

	_ "embed"

	"go.tbhb.dev/afakt/internal/modules/knowledge/internal/domain"
	"go.tbhb.dev/afakt/internal/modules/knowledge/internal/domain/kbquery"
)

const (
	orchard  = "orchard/index.md"
	tree     = "orchard/tree.md"
	plum     = "orchard/deep/plum.md"
	neighbor = "orchard-old/tree.md"
	seed     = "seed.yaml"

	address   = "https://example.invalid/soil"
	unusedKey = "x-unused"
	hidden    = "broken.md"
	unused    = "eaten-by" // Only the schemas have this relation.
)

const relationsKey = "x-afakt-relations"

var errOutside = errors.New("path outside the repository")

//nolint:exhaustruct_v5 // The query reads only these fields.
func garden() *domain.Corpus {
	relations := func(name, id string, grows ...any) *domain.Page {
		return &domain.Page{Path: name, Data: map[string]any{
			// A relation can have the name of a fixed filter.
			idKey: id, relationsKey: map[string]any{"grows-on": grows, "tag": grows},
		}}
	}

	corpus := &domain.Corpus{Pages: []*domain.Page{
		relations(orchard, "farm"),
		relations(tree, "twin", "."),
		relations(neighbor, "twin", address),
		relations(plum, "", "../tree.md", ".."),
		relations(seed, "", neighbor, hidden),
		{Path: hidden, Unreadable: "Page is empty.", Data: map[string]any{
			unusedKey:           "",
			idKey:               "hidden",
			"x-afakt-relations": map[string]any{"hidden-by": []any{seed}},
		}},
	}}

	for index, value := range []any{nil, "", []any{}, map[string]any{}, false} {
		corpus.Pages[index].Data["x-note"] = value
	}

	corpus.Pages[0].Data["x-full"] = "a"
	corpus.Pages[1].Data["x-full"] = []any{"a"}
	corpus.Pages[2].Data["x-full"] = map[string]any{"a": nil}

	return corpus
}

// inOrchard places arguments as if someone had typed them in orchard.
func inOrchard(argument string) kbquery.Place {
	name := path.Join("orchard", argument)
	if strings.HasPrefix(name, "..") {
		return kbquery.Place{
			Path: "", Folder: false, Err: fmt.Errorf("%w: %q", errOutside, argument),
		}
	}

	return kbquery.Place{Path: name, Folder: name != "orchard/typo", Err: nil}
}

func search(
	corpus *domain.Corpus, filters []string, relations ...string,
) (kbquery.Answer, error) {
	return query(
		kbquery.Input{Corpus: corpus, Relations: relations, Texts: nil}, filters, inOrchard,
	)
}

func TestPlaces(t *testing.T) {
	t.Parallel()

	for _, row := range []struct{ filters, paths, unmatched []string }{
		{[]string{"folder:."}, []string{plum, orchard, tree}, nil},
		{[]string{"folder:.", "folder:deep"}, []string{plum}, nil},
		{[]string{"folder:.."}, []string{neighbor, plum, orchard, tree, seed}, nil},
		{[]string{"folder:none"}, nil, []string{"folder:none"}},
		{[]string{"grows-on:index.md"}, []string{plum, tree}, nil},
		{[]string{"grows-on:."}, []string{plum, tree}, nil},
		{[]string{"grows-on:farm"}, []string{plum, tree}, nil},
		{[]string{"grows-on:farm", "grows-on:tree.md"}, []string{plum}, nil},
		{[]string{"grows-on:twin"}, []string{plum, seed}, nil},
		{[]string{"grows-on:" + address}, []string{neighbor}, nil},
		{[]string{"grows-on:" + address + "/"}, nil, []string{"grows-on:" + address + "/"}},
		{[]string{"grows-on:../seed.yaml"}, nil, []string{"grows-on:../seed.yaml"}},
		{[]string{unused + ":index.md"}, nil, []string{unused + ":index.md"}},
		{[]string{"tag:index.md"}, nil, []string{"tag:index.md"}},
		{[]string{"without:x-note"}, []string{neighbor, plum, orchard, tree}, nil},
		{[]string{"without:x-full"}, []string{plum, seed}, nil},
		{[]string{"without:x-afakt-relations"}, nil, nil},
		{[]string{"without:x-afakt-id", "without:x-note"}, []string{plum}, nil},
	} {
		answer, err := search(garden(), row.filters, "grows-on", unused)

		paths := make([]string, 0, len(answer.Results))
		for _, result := range answer.Results {
			paths = append(paths, result.Path)
		}

		if err != nil || !slices.Equal(paths, row.paths) ||
			!slices.Equal(answer.Unmatched, row.unmatched) {
			t.Errorf("%q: got %q, unmatched %q, %v", row.filters, paths, answer.Unmatched, err)
		}
	}
}

func TestPlaceErrors(t *testing.T) {
	t.Parallel()

	const noTarget = ": no readable page or record has the ID "

	for _, row := range []struct {
		filter, want string
	}{
		{"Policy", `"Policy" isn't a filter. Write NAME:VALUE, such as tag:docs`},
		{"folder:../../x", `folder: path outside the repository: "../../x"`},
		{"folder:typo", "folder: no folder has the path orchard/typo"},
		{"code:../../x", `code: path outside the repository: "../../x"`},
		{"grows-on:../../x", `grows-on: path outside the repository: "../../x"`},
		{"grows-on:x", "grows-on" + noTarget + `"x" or the path orchard/x`},
		{"grows-on:hidden", "grows-on" + noTarget + `"hidden" or the path orchard/hidden`},
		{"grows-on:../broken.md", "grows-on" + noTarget + `"../broken.md" or the path broken.md`},
		{unused + ":x", unused + noTarget + `"x" or the path orchard/x`},
		{"without:" + unusedKey, `no file has the key "x-unused"`},
		// Only the unreadable file has the field.
		{"field." + unusedKey + ":x", `no file has a value to compare in the field "x-unused"`},
		{"hidden-by:x", `unknown filter "hidden-by". ` +
			`Filters: code, eaten-by, folder, grows-on, id, status, tag, type, without`},
	} {
		_, err := search(garden(), []string{row.filter}, unused)

		usage, ok := errors.AsType[*kbquery.UsageError](err)
		if !ok || usage.Error() != row.want {
			t.Errorf("%s: got %v, want %s", row.filter, err, row.want)
		}
	}
}

// Someone has to correct the schemas, and not the filters.
func TestRelationNamedLikeFilter(t *testing.T) {
	t.Parallel()

	_, err := search(garden(), nil, unused, "tag")
	if _, usage := errors.AsType[*kbquery.UsageError](err); err == nil || usage ||
		!strings.HasSuffix(err.Error(), " with the name of a filter: tag") {
		t.Errorf("got %v", err)
	}
}

// A folder has a file exactly if the file's path starts with all of its parts.
func TestFolderParts(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		parts := rapid.SliceOfN(rapid.SampledFrom([]string{"a", "ab", "b"}), 1, 4)
		folder, file := parts.Draw(run, "folder"), parts.Draw(run, "file")
		want := len(file) > len(folder) && slices.Equal(file[:len(folder)], folder)

		//nolint:exhaustruct_v5 // The query reads only the path.
		answer, err := query(kbquery.Input{
			Corpus: &domain.Corpus{Pages: []*domain.Page{{Path: path.Join(file...)}}},
		}, []string{"folder:" + path.Join(folder...)}, asIs)
		if err != nil || (len(answer.Results) == 1) != want {
			run.Errorf("got %+v, %v", answer, err)
		}
	})
}

//go:embed testdata/context.json
var contextFixture []byte

func TestAssemble(t *testing.T) {
	t.Parallel()

	var fixture struct {
		Pages  map[string]map[string]any `json:"pages"`
		Files  []string                  `json:"files"`
		Starts []string                  `json:"starts"`
		Want   json.RawMessage           `json:"want"`
	}

	err := json.Unmarshal(contextFixture, &fixture)
	if err != nil {
		t.Fatal(err)
	}

	corpus := &domain.Corpus{Files: fixture.Files, Pages: nil, SitePages: nil}
	for _, path := range slices.Sorted(maps.Keys(fixture.Pages)) {
		page := new(domain.Page)
		page.Path, page.Data, page.Kind.StatusKey = path, fixture.Pages[path], "status"
		page.Unreadable, _ = page.Data["unreadable"].(string)
		corpus.Pages = append(corpus.Pages, page)
	}

	answer := kbquery.Assemble(corpus, nil, fixture.Starts)

	got, err := json.MarshalIndent(answer, "  ", "  ")
	if err != nil || !bytes.Equal(got, fixture.Want) {
		t.Errorf("got %s, want %s, error %v", got, fixture.Want, err)
	}
}

// The answer names the code that a page is about, and not only the folder above it.
func TestAssembleBelowFolder(t *testing.T) {
	t.Parallel()

	const stone = "deep/low/stone.go"

	page := file(tree, "Guide", "", "", "")
	page.Data["x-afakt-paths"] = []any{stone}
	corpus := &domain.Corpus{Pages: []*domain.Page{page}, SitePages: nil, Files: nil}

	for _, start := range []string{".", "deep", "deep/", "deep/low", stone} {
		answer := kbquery.Assemble(corpus, nil, []string{start})
		if len(answer.Index) != 1 || answer.Index[0].Step.From != stone {
			t.Errorf("%s: got %+v", start, answer)
		}
	}
}

// A folder also starts from the pages inside it, so what they describe binds.
func TestAssemblePagesInFolder(t *testing.T) {
	t.Parallel()

	page := file("deep/low/page.md", "Architecture", "", "", "")
	page.Data[relationsKey] = map[string]any{"describes": []any{"../../need.yaml"}}
	need := file("need.yaml", "Requirement", "", "", "")
	corpus := &domain.Corpus{Pages: []*domain.Page{page, need}, SitePages: nil, Files: nil}

	for _, start := range []string{".", "deep", "deep/", "deep/low"} {
		answer := kbquery.Assemble(corpus, nil, []string{start})
		if len(answer.Binding) != 1 || len(answer.Index) != 1 ||
			answer.Index[0].Step.From != start || answer.Index[0].Step.By != "path" {
			t.Errorf("%s: got %+v", start, answer)
		}
	}

	for _, start := range []string{"dee", "low", "deep/low/page"} {
		if answer := kbquery.Assemble(corpus, nil, []string{start}); len(answer.Index) != 0 {
			t.Errorf("%s: got %+v", start, answer)
		}
	}
}

func TestAssembleAnyGraph(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		count := rapid.IntRange(3, 12).Draw(run, "pages")
		edges := rapid.SliceOfN(rapid.IntRange(1, count-1), count, count).Draw(run, "extra links")
		corpus := new(domain.Corpus)

		// A described retired record enters a replacement cycle with extra links.
		for index, target := range edges {
			page := file(strconv.Itoa(index), "Requirement", "", "", "")
			page.Data[relationsKey] = map[string]any{
				"superseded-by": []any{strconv.Itoa(index%(count-1) + 1), strconv.Itoa(target)},
			}
			corpus.Pages = append(corpus.Pages, page)
		}

		corpus.Pages[0].Data[relationsKey] = map[string]any{"describes": []any{"1"}}
		withStatus(corpus.Pages[1], "status", "retired")
		got := kbquery.Assemble(corpus, nil, []string{"0"})

		seen := make(map[string]bool, count)

		for _, item := range slices.Concat(got.Binding, got.Index) {
			if seen[item.Path] || (item.Path == "1") != (item.Number == "") {
				run.Fatalf("%s has wrong binding status or appears twice", item.Path)
			}

			seen[item.Path] = true
		}

		if len(seen) != count {
			run.Fatalf("assembled %d records, want %d", len(seen), count)
		}
	})
}
