// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package domain_test

import (
	"reflect"
	"slices"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/knowledge/internal/domain"
)

func TestRuleID(t *testing.T) {
	t.Parallel()

	const name, own = "docs/src/rules/a.yaml", "ns:topic"

	topic := file(name, "Rules", own, "A", "")
	words := map[string]any{levelKey: must, ruleKey: "Do it."}
	topic.Data["x-afakt-rules"] = map[string]any{activeRuleID: words}
	topic.Data["x-afakt-retired-rules"] = []any{oldRuleID}
	corpus := &domain.Corpus{SitePages: nil, Files: nil, Pages: []*domain.Page{topic}}

	active := &domain.Rule{ID: activeRuleID, State: "active", Level: must, Text: "Do it."}
	retired := &domain.Rule{ID: oldRuleID, State: "retired", Level: "", Text: ""}

	for _, row := range []struct {
		filters []string
		found   bool
		rule    *domain.Rule
	}{
		{[]string{"id:a-002"}, true, active},
		{[]string{"id:a-001"}, true, retired},
		{[]string{"id:a-003"}, false, nil},
		{[]string{"id:" + own}, true, nil},
		{[]string{"type:Rules"}, true, nil},
	} {
		input := domain.Input{Corpus: corpus, Relations: nil, Texts: nil}

		answer, err := query(input, row.filters, asIs)
		if err != nil {
			t.Fatal(err)
		}

		var unmatched []string
		if !row.found {
			unmatched = row.filters
		}

		if (len(answer.Results) == 1) != row.found || !slices.Equal(answer.Unmatched, unmatched) {
			t.Fatalf("%q: got %+v, unmatched %q", row.filters, answer.Results, answer.Unmatched)
		}

		if row.found && !reflect.DeepEqual(answer.Results[0].Rule, row.rule) {
			t.Errorf("%q: got rule %+v, want %+v", row.filters, answer.Results[0].Rule, row.rule)
		}
	}
}
