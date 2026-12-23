// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package kb_test

import (
	"testing"

	"go.tbhb.dev/afakt/internal/domain/kb"
)

func TestPagePlace(t *testing.T) {
	t.Parallel()

	var page kb.Page

	page.Fields = map[string]kb.Span{
		"tags":         {Start: 1, End: 9},
		"tags[1]":      {Start: 4, End: 8},
		"owner":        {Start: 10, End: 30},
		"owner.name":   {Start: 17, End: 30},
		"links[0].url": {Start: 40, End: 50},
	}

	for _, row := range []struct {
		key  string
		want kb.Span
	}{
		{"owner.name", page.Fields["owner.name"]},
		{"owner.mail", page.Fields["owner"]},
		{"owner.name.first", page.Fields["owner.name"]},
		{"tags[1]", page.Fields["tags[1]"]},
		{"tags[2]", page.Fields["tags"]},
		{"tags[1].label", page.Fields["tags[1]"]},
		{"title", kb.Span{Start: 0, End: 0}},
		{"links[1].url", kb.Span{Start: 0, End: 0}},
	} {
		if got := page.Place(row.key); got != row.want {
			t.Errorf("place %q: got %v, want %v", row.key, got, row.want)
		}
	}
}
