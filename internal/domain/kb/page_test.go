// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package kb_test

import (
	"testing"

	"go.tbhb.dev/afakt/internal/domain/kb"
)

func TestCorpus(t *testing.T) {
	t.Parallel()
	a := &kb.Page{Path: "docs/a.md", Data: map[string]any{"type": "Standard", "x-afakt-id": "one", "status": "active"}, Fields: map[string]kb.Span{"items": {Start: 1, End: 5}}}
	b := &kb.Page{Path: "docs/b.md", Data: map[string]any{"x-afakt-id": "one"}}
	c := kb.NewCorpus([]*kb.Page{b, a}, map[string]kb.Kind{"Standard": {StatusKey: "status"}})
	if c.Pages[0] != a || c.At(b.Path) != b || len(c.WithID("one")) != 2 || c.WithID("one")[0] != a || a.Status() != "active" {
		t.Fatal("incorrect corpus indexes or kind")
	}
	if a.Place("items[0].file") != a.Fields["items"] || a.Resolve("../index.md") != "index.md" {
		t.Fatal("incorrect field or link resolution")
	}
}
