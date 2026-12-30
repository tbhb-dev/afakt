// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package domain_test

import (
	"slices"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/knowledge/internal/domain"
)

func TestRules(t *testing.T) {
	t.Parallel()

	const (
		record, topic = "docs/src/rules/a.yaml", "Rules"
		statusKey     = "x-afakt-rules-status"
		words         = "Do it."
		ruleKey       = "rule"
		typeKey       = "type"
		approved      = "approved"
	)

	active := domain.PageRule{
		ID: "a-002", Key: "x-afakt-rules.a-002", Retired: false, Level: "must", Text: words,
	}
	gone := domain.PageRule{
		ID: "a-001", Key: "x-afakt-retired-rules[0]", Retired: true, Level: "", Text: "",
	}

	for name, row := range map[string]struct {
		path, kind, status, unreadable string
		want                           []domain.PageRule
	}{
		"both":          {record, topic, approved, "", []domain.PageRule{active, gone}},
		"retired topic": {record, topic, "retired", "", []domain.PageRule{gone}},
		"unreadable":    {record, topic, approved, "Empty.", nil},
		"a page":        {"docs/src/content/docs/a.md", topic, approved, "", nil},
		"another type":  {record, "Policy", approved, "", nil},
	} {
		var page domain.Page

		page.Kind.StatusKey, page.Path, page.Unreadable = statusKey, row.path, row.unreadable
		fields := map[string]any{"level": "must", ruleKey: words}
		page.Data = map[string]any{
			typeKey: row.kind, statusKey: row.status,
			"x-afakt-rules":         map[string]any{active.ID: fields},
			"x-afakt-retired-rules": []any{"a-001", 7},
		}

		if got := page.Rules(); !slices.Equal(got, row.want) {
			t.Errorf("%s: got %+v, want %+v", name, got, row.want)
		}
	}
}
