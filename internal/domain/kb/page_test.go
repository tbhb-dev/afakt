// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package kb_test

import (
	"testing"

	"go.tbhb.dev/afakt/internal/domain/kb"
)

func TestCorpus(t *testing.T) {
	t.Parallel()

	first, second := new(kb.Page), new(kb.Page)
	first.Path, second.Path = "docs/first.md", "docs/second.md"
	first.Data = map[string]any{"type": "Standard", "x-afakt-id": "one", "status": "active"}
	second.Data = map[string]any{"x-afakt-id": "one"}
	first.Fields = map[string]kb.Span{"items": {Start: 1, End: 5}}

	kinds := map[string]kb.Kind{"Standard": {StatusKey: "status"}}

	c := kb.NewCorpus([]*kb.Page{second, first}, kinds)
	if c.Pages[0] != first || c.At(second.Path) != second || len(c.WithID("one")) != 2 ||
		first.Status() != "active" {
		t.Fatal("incorrect corpus indexes or kind")
	}

	if first.Place("items[0].file") != first.Fields["items"] {
		t.Fatal("incorrect field location")
	}
}
