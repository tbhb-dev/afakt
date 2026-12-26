// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package kbquery_test

import (
	"errors"
	"reflect"
	"slices"
	"testing"

	"go.tbhb.dev/afakt/internal/domain/kb"
	"go.tbhb.dev/afakt/internal/domain/kbquery"
)

const (
	apple  = "a/apple.md"
	pear   = "b/pear.md"
	carrot = "c/carrot.yaml"
	broken = "a/broken.md"

	idKey  = "x-afakt-id"
	fruit  = "Fruit"
	sweet  = "sweet"
	fruits = "type:Fruit"
	reds   = "tag:red"
	oneID  = "id:apple"
	noTag  = "tag:rde"
	ripe   = "ripe"
	raw    = "status:raw"
)

//nolint:exhaustruct_v5 // The query reads only these fields.
func file(name, kind, id, title, description string, tags ...any) *kb.Page {
	return &kb.Page{Path: name, Data: map[string]any{
		"type": kind, idKey: id, "title": title, "description": description, "tags": tags,
	}}
}

func withStatus(page *kb.Page, key, value string) *kb.Page {
	page.Kind.StatusKey, page.Data[key] = key, value

	return page
}

// corpus holds its files in another order than that of their paths.
func corpus() *kb.Corpus {
	unreadable := file(broken, fruit, "", "", "", sweet)
	unreadable.Unreadable = "Page is empty."

	// The keys of other types don't count.
	carrots := file(carrot, "Root", "", "", "", sweet)
	carrots.Data["status"] = ripe
	pears := file(pear, fruit, "ns:pear", "", "", "green", sweet)
	pears.Data["status"] = "raw"

	return &kb.Corpus{SitePages: nil, Pages: []*kb.Page{
		carrots,
		withStatus(pears, "x-fruit-status", ripe),
		unreadable,
		withStatus(file(apple, fruit, "apple", "Apple", "Red.", "red", sweet), "status", ripe),
	}}
}

func run(t *testing.T, filters ...string) kbquery.Answer {
	t.Helper()

	answer, err := kbquery.Run(
		kbquery.Input{
			Corpus: corpus(), Filters: filters, Relations: nil,
			Path: nil, HasFolder: nil, Texts: nil,
		},
	)
	if err != nil {
		t.Fatalf("%q: %v", filters, err)
	}

	if answer.Read != 3 || !slices.Equal(answer.Unreadable, []string{broken}) {
		t.Errorf("%q: read %d, unreadable %q", filters, answer.Read, answer.Unreadable)
	}

	return answer
}

func TestRun(t *testing.T) {
	t.Parallel()

	for _, row := range []struct{ filters, paths, unmatched []string }{
		{nil, []string{apple, pear, carrot}, nil},
		{[]string{fruits}, []string{apple, pear}, nil},
		{[]string{fruits, "tag:green"}, []string{pear}, nil},
		{[]string{"tag:sweet"}, []string{apple, pear, carrot}, nil},
		{[]string{"tag:sweet", reds}, []string{apple}, nil},
		{[]string{oneID}, []string{apple}, nil},
		{[]string{"id:ns:pear"}, []string{pear}, nil},
		{[]string{"type:fruit"}, nil, []string{"type:fruit"}},
		{[]string{fruits, noTag}, nil, []string{noTag}},
		{[]string{noTag, noTag}, nil, []string{noTag}},
		{[]string{"type:Root", reds}, nil, nil},
		{[]string{"status:ripe"}, []string{apple, pear}, nil},
		{[]string{raw}, nil, []string{raw}},
	} {
		answer := run(t, row.filters...)

		paths := make([]string, 0, len(answer.Results))
		for _, result := range answer.Results {
			paths = append(paths, result.Path)
		}

		if !slices.Equal(paths, row.paths) || !slices.Equal(answer.Unmatched, row.unmatched) {
			t.Errorf("%q: got %q, unmatched %q", row.filters, paths, answer.Unmatched)
		}
	}
}

func TestResultFields(t *testing.T) {
	t.Parallel()

	want := []kbquery.Result{
		{
			ID: "apple", Path: apple, Type: fruit, Status: ripe,
			Title: "Apple", Description: "Red.",
		},
		{ID: "ns:pear", Path: pear, Type: fruit, Status: ripe, Title: pear, Description: ""},
	}
	if got := run(t, fruits).Results; !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestResultTexts(t *testing.T) {
	t.Parallel()

	const name, summary, text = "Pear", "Green.", "pear!"

	//nolint:exhaustruct_v5 // A piece needs only a key.
	texts := map[string][]kb.Piece{fruit: {{Key: idKey, After: "!"}}}

	for _, row := range []struct{ kind, title, description, wantTitle, wantDescription string }{
		{fruit, "", "", text, ""},
		{fruit, "", summary, text, summary},
		{fruit, name, "", name, text},
		{fruit, name, summary, name, summary},
		{"Root", "", "", pear, ""},
		{"Root", name, "", name, ""},
	} {
		page := file(pear, row.kind, "pear", row.title, row.description)

		answer, err := kbquery.Run(kbquery.Input{
			Corpus:  &kb.Corpus{SitePages: nil, Pages: []*kb.Page{page}},
			Filters: nil, Relations: nil, Path: nil, HasFolder: nil, Texts: texts,
		})
		if err != nil {
			t.Fatal(err)
		}

		got := answer.Results[0]
		if got.Title != row.wantTitle || got.Description != row.wantDescription {
			t.Errorf("%+v: got %q, %q", row, got.Title, got.Description)
		}
	}
}

func TestUsageErrors(t *testing.T) {
	t.Parallel()

	const once = " can be given only once, because a file has one"

	for _, row := range []struct {
		filters []string
		want    string
	}{
		{[]string{"typ:Fruit"}, `unknown filter "typ". Filters: code, folder, id, status, tag, type, without`},
		{[]string{"Policy"}, `"Policy" isn't a filter. Write NAME:VALUE, such as tag:docs`},
		{[]string{":Fruit"}, `":Fruit" isn't a filter. Write NAME:VALUE, such as tag:docs`},
		{[]string{"tag:"}, `"tag:" isn't a filter. Write NAME:VALUE, such as tag:docs`},
		{[]string{fruits, reds, "type:Root"}, "type" + once},
		{[]string{oneID, oneID}, "id" + once},
		{[]string{raw, raw}, "status" + once},
	} {
		_, err := kbquery.Run(
			kbquery.Input{
				Corpus: corpus(), Filters: row.filters, Relations: nil,
				Path: nil, HasFolder: nil, Texts: nil,
			},
		)

		usage, ok := errors.AsType[*kbquery.UsageError](err)
		if !ok || usage.Error() != row.want {
			t.Errorf("%q: got %v, want %s", row.filters, err, row.want)
		}
	}
}

func TestCodeFilter(t *testing.T) {
	t.Parallel()

	page := file("a.md", fruit, "", "", "")
	page.Data["x-afakt-paths"], page.Data["x-afakt-reason"] = []any{"cmd/"}, "Because."

	for filter, want := range map[string][]kb.Line{
		"code:cmd/new/main.go": {{Key: "reason", Text: "Because."}},
		"code:cmdutil/a.go":    nil,
	} {
		//nolint:exhaustruct_v5 // The filter needs only a corpus and paths.
		answer, err := kbquery.Run(kbquery.Input{
			Corpus:  &kb.Corpus{Pages: []*kb.Page{page}},
			Filters: []string{filter},
			Path:    func(argument string) (string, error) { return argument, nil },
		})
		if err != nil {
			t.Fatal(err)
		}

		if want == nil {
			if len(answer.Results) != 0 || !slices.Equal(answer.Unmatched, []string{filter}) {
				t.Errorf("%s: got %+v", filter, answer)
			}

			continue
		}

		if len(answer.Results) != 1 || !slices.Equal(answer.Results[0].Lines, want) {
			t.Errorf("%s: got %+v", filter, answer.Results)
		}
	}
}
