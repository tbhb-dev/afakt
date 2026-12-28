// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package kb_test

import (
	"slices"
	"testing"

	"go.tbhb.dev/afakt/internal/domain/kb"
)

func TestRules(t *testing.T) {
	t.Parallel()

	const record, retired = "docs/src/rules/a.yaml", "x-afakt-retired-rules[0]"

	active := kb.Rule{ID: "a-002", Key: "x-afakt-rules.a-002", Retired: false, Level: "must", Text: "Do it."}
	gone := kb.Rule{ID: "a-001", Key: retired, Retired: true, Level: "", Text: ""}

	for name, row := range map[string]struct {
		path, kind, status, unreadable string
		want                           []kb.Rule
	}{
		"both":          {record, "Rules", "approved", "", []kb.Rule{active, gone}},
		"retired topic": {record, "Rules", "retired", "", []kb.Rule{gone}},
		"unreadable":    {record, "Rules", "approved", "Empty.", nil},
		"a page":        {"docs/src/content/docs/a.md", "Rules", "approved", "", nil},
		"another type":  {record, "Guide", "approved", "", nil},
	} {
		//nolint:exhaustruct_v5 // The rules come from these fields.
		page := &kb.Page{
			Kind: kb.Kind{StatusKey: "status"}, Path: row.path, Unreadable: row.unreadable,
			Data: map[string]any{
				"type": row.kind, "status": row.status,
				"x-afakt-rules":         map[string]any{"a-002": map[string]any{"level": "must", "rule": "Do it."}},
				"x-afakt-retired-rules": []any{"a-001", 7},
			},
		}

		if got := page.Rules(); !slices.Equal(got, row.want) {
			t.Errorf("%s: got %+v, want %+v", name, got, row.want)
		}
	}
}
