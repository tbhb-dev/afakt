// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package domain_test

import (
	"slices"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/knowledge/internal/domain"
)

//nolint:exhaustruct_v5 // Pieces and pages set only the fields under inspection.
func TestText(t *testing.T) {
	t.Parallel()

	const when, what, end, juicy = "season", "fruit", "end", "juicy"

	pieces := []domain.Piece{
		{Key: when, Before: "in ", Between: " or ", After: ", "},
		{Key: "fruit.name", Before: "élan ", After: " ", Bare: "kiwi"},
		{Key: "fruit.taste.now", Before: "is "},
		{Key: end},
	}

	named := func(name string) map[string]any {
		return map[string]any{what: map[string]any{"name": name}}
	}

	for _, row := range []struct {
		data   map[string]any
		pieces []domain.Piece
		want   string
	}{
		{map[string]any{
			when: "May",
			what: map[string]any{"name": "pear", "taste": map[string]any{"now": juicy}},
			end:  ".",
		}, pieces, "In May, élan pear is juicy."},
		{map[string]any{when: []any{"May", 3, "June"}}, pieces, "In May or June, "},
		{named("pear"), pieces, "Élan pear "},
		{named("kiwi"), pieces, "kiwi "},
		{map[string]any{end: juicy}, pieces, juicy},
		{map[string]any{when: "", what: []any{}, end: juicy}, pieces, juicy},
		{map[string]any{when: 3, what: "pear", end: []any{}}, pieces, ""},
		{map[string]any{end: juicy}, nil, ""},
		{nil, pieces, ""},
	} {
		page := &domain.Page{Data: row.data}
		if got := page.Text(row.pieces); got != row.want {
			t.Errorf("%v: got %q, want %q", row.data, got, row.want)
		}
	}
}

func TestLines(t *testing.T) {
	t.Parallel()

	const level, must = "level", "must"

	page := new(domain.Page)
	page.Data = map[string]any{
		"x-afakt-scope": "S", "x-afakt-reason": "R", "x-afakt-consequence": "",
		"x-afakt-verification": map[string]any{
			"b": map[string]any{"shows": "B"}, "a": map[string]any{"shows": "A"},
		},
		"x-afakt-requirements": []any{map[string]any{"id": "z", "text": "Z"}},
		"x-afakt-rules": map[string]any{
			"r-2": map[string]any{level: "should", "rule": "two"},
			"r-1": map[string]any{level: must, "rule": "one"},
			"r-3": map[string]any{level: must},
		},
		"x-afakt-exceptions": []any{"E", 1},
	}
	want := []domain.Line{
		{Key: "scope", Text: "S"},
		{Key: "reason", Text: "R"},
		{Key: "a", Text: "A"},
		{Key: "b", Text: "B"},
		{Key: "z", Text: "Z"},
		{Key: "r-1", Text: "must: one"},
		{Key: "r-2", Text: "should: two"},
		{Key: "exception", Text: "E"},
	}

	if got := page.Lines(); !slices.Equal(got, want) {
		t.Errorf("got %+v", got)
	}
}
