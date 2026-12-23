// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package kb_test

import (
	"slices"
	"testing"

	"go.tbhb.dev/afakt/internal/domain/kb"
)

//nolint:exhaustruct_v5 // Tests set only the fields under inspection.
func TestPlace(t *testing.T) {
	t.Parallel()

	span := kb.Span{Start: 2, End: 5}
	page := kb.Page{Fields: map[string]kb.Span{"links": span}}

	for key, want := range map[string]kb.Span{"links": span, "links[0]": span, "links[0].target": span, "unknown": {}} {
		if got := page.Place(key); got != want {
			t.Errorf("Place(%q) = %v, want %v", key, got, want)
		}
	}
}

//nolint:exhaustruct_v5 // Tests set only the fields under inspection.
func TestCorpus(t *testing.T) {
	t.Parallel()

	const identifier = "one"

	first := &kb.Page{
		Path: "a.md",
		Data: map[string]any{"id": identifier, "type": "Guide", "status": kb.WIP},
	}
	second := &kb.Page{Path: "b.md", Data: map[string]any{"id": identifier, "type": 3}}
	corpus := kb.Corpus{Pages: []*kb.Page{first, second}}

	if first.ID() != identifier || first.Type() != "Guide" || first.Status() != kb.WIP {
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
