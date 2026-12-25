// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package kb_test

import (
	"testing"

	"go.tbhb.dev/afakt/internal/domain/kb"
)

//nolint:exhaustruct_v5 // Pieces and pages set only the fields under inspection.
func TestText(t *testing.T) {
	t.Parallel()

	const when, what, end, juicy = "season", "fruit", "end", "juicy"

	pieces := []kb.Piece{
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
		pieces []kb.Piece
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
		page := &kb.Page{Data: row.data}
		if got := page.Text(row.pieces); got != row.want {
			t.Errorf("%v: got %q, want %q", row.data, got, row.want)
		}
	}
}
