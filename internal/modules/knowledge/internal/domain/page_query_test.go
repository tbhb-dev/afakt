// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package domain_test

import (
	"errors"
	"reflect"
	"slices"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/knowledge/internal/domain"
)

const (
	must         = "must"
	tagsKey      = "tags"
	titleKey     = "title"
	typeKey      = "type"
	levelKey     = "level"
	policyType   = "Policy"
	oldRuleID    = "a-001"
	activeRuleID = "a-002"
	ruleKey      = "rule"
	apple        = "a/apple.md"
	pear         = "b/pear.md"
	carrot       = "c/carrot.yaml"
	broken       = "a/broken.md"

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
func file(name, kind, id, title, description string, tags ...any) *domain.Page {
	return &domain.Page{Path: name, Data: map[string]any{
		typeKey: kind, idKey: id, titleKey: title, "description": description, tagsKey: tags,
	}}
}

func withStatus(page *domain.Page, key, value string) *domain.Page {
	page.Kind.StatusKey, page.Data[key] = key, value

	return page
}

// corpus holds its files in another order than that of their paths.
func corpus() *domain.Corpus {
	unreadable := file(broken, fruit, "", "", "", sweet)
	unreadable.Unreadable = "Page is empty."

	// The keys of other types don't count.
	carrots := file(carrot, "Root", "", "", "", sweet)
	carrots.Data["status"] = ripe
	pears := file(pear, fruit, "ns:pear", "", "", "green", sweet)
	pears.Data["status"] = "raw"
	pears.Data["x-afakt-paths"] = []any{"cmd/"}
	pears.Data["x-risk"] = map[string]any{levelKey: "high", "score": 6.15}

	return &domain.Corpus{SitePages: nil, Files: nil, Pages: []*domain.Page{
		carrots,
		withStatus(pears, "x-fruit-status", ripe),
		unreadable,
		withStatus(file(apple, fruit, "apple", "Apple", "Red.", "red", sweet), "status", ripe),
	}}
}

// asIs takes each argument for a path of a folder.
func asIs(argument string) domain.Place {
	return domain.Place{Path: argument, Folder: true, Err: nil}
}

// newQuery adds the filters as the command does, with the places that place knows.
func newQuery(
	input domain.Input, filters []string, place func(argument string) domain.Place,
) (*domain.Query, error) {
	query, err := domain.NewQuery(input)
	if err != nil {
		return nil, errors.Join(err)
	}

	for _, text := range filters {
		filter, err := query.Parse(text)
		if err != nil {
			return nil, errors.Join(err)
		}

		err = query.Add(filter, place(filter.Path))
		if err != nil {
			return nil, errors.Join(err)
		}
	}

	return query, nil
}

func query(
	input domain.Input, filters []string, place func(argument string) domain.Place,
) (domain.Answer, error) {
	query, err := newQuery(input, filters, place)
	if err != nil {
		return domain.Answer{}, err
	}

	return query.Run(), nil
}

func run(t *testing.T, filters ...string) domain.Answer {
	t.Helper()

	answer, err := query(
		domain.Input{Corpus: corpus(), Relations: nil, Texts: nil}, filters, asIs,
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
		{[]string{"code:cmd/new/main.go"}, []string{pear}, nil},
		{[]string{"code:cmdutil/a.go"}, nil, []string{"code:cmdutil/a.go"}},
		{[]string{"field.x-risk.level:high"}, []string{pear}, nil},
		{[]string{"field.tags:red"}, []string{apple}, nil},
		{[]string{"field.tags:sweet", "field.tags:green"}, []string{pear}, nil},
		{[]string{"field.x-afakt-id:ns:pear"}, []string{pear}, nil},
		{[]string{"field.x-risk.score:6.15", fruits}, []string{pear}, nil},
		{[]string{"field.tags:rde"}, nil, []string{"field.tags:rde"}},
		// The schema of the pear has another status key than "status".
		{[]string{"field.status:raw"}, []string{pear}, nil},
		{[]string{"status:ripe", "field.status:raw"}, []string{pear}, nil},
		{[]string{"field.status:ripe"}, []string{apple, carrot}, nil},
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

	want := []domain.Result{
		{
			ID: "apple", Path: apple, Type: fruit, Status: ripe,
			Title: "Apple", Description: "Red.", Rule: nil,
		},
		{
			ID:          "ns:pear",
			Path:        pear,
			Type:        fruit,
			Status:      ripe,
			Title:       pear,
			Description: "",
			Rule:        nil,
		},
	}
	if got := run(t, fruits).Results; !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestResultTexts(t *testing.T) {
	t.Parallel()

	const name, summary, text = "Pear", "Green.", "pear!"

	//nolint:exhaustruct_v5 // A piece needs only a key.
	texts := map[string][]domain.Piece{fruit: {{Key: idKey, After: "!"}}}

	for _, row := range []struct{ kind, title, description, wantTitle, wantDescription string }{
		{fruit, "", "", text, ""},
		{fruit, "", summary, text, summary},
		{fruit, name, "", name, text},
		{fruit, name, summary, name, summary},
		{"Root", "", "", pear, ""},
		{"Root", name, "", name, ""},
	} {
		page := file(pear, row.kind, "pear", row.title, row.description)

		answer, err := query(domain.Input{
			Corpus:    &domain.Corpus{SitePages: nil, Files: nil, Pages: []*domain.Page{page}},
			Relations: nil, Texts: texts,
		}, nil, asIs)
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
		{[]string{fruits, reds, "type:Root"}, typeKey + once},
		{[]string{oneID, oneID}, "id" + once},
		{[]string{raw, raw}, "status" + once},
		{[]string{"field.typo:x"}, `no file has a value to compare in the field "typo"`},
		{[]string{"field.x-risk:high"}, `no file has a value to compare in the field "x-risk"`},
		{[]string{"field.title:"}, `"field.title:" isn't a filter. Write NAME:VALUE, such as tag:docs`},
	} {
		_, err := query(
			domain.Input{Corpus: corpus(), Relations: nil, Texts: nil}, row.filters, asIs,
		)

		usage, ok := errors.AsType[*domain.UsageError](err)
		if !ok || usage.Error() != row.want {
			t.Errorf("%q: got %v, want %s", row.filters, err, row.want)
		}
	}
}
