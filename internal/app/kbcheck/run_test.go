// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package kbcheck_test

import (
	"testing"

	"go.tbhb.dev/afakt/internal/app/kbcheck"
	"go.tbhb.dev/afakt/internal/domain/kb"
	"go.tbhb.dev/afakt/internal/domain/kblint"
)

type schema []kbcheck.Failure

func (s schema) Check(*kb.Page) []kbcheck.Failure { return s }

//nolint:exhaustruct_v5 // The tests supply only the relevant fields.
func TestRun(t *testing.T) {
	t.Parallel()

	check := kblint.CorpusCheck(func(_ *kb.Page, c *kb.Corpus, emit kblint.Emit) {
		emit(kblint.Problem{Related: []kblint.Related{{Page: c.Pages[0].Path}}})
	})
	rule := kblint.Rule{Name: "page.unreadable", Level: kblint.Error, Check: kblint.SchemaCheck{}}
	rule.Summary, rule.Why, rule.Fix = "Unreadable page", "Readers need it", "Repair it"
	missing := rule
	missing.Name, missing.Missing, missing.Check = "content.missing", true, check

	base := rule
	base.Name = "base.removed"
	base.Check = kblint.BaseCheck(
		func(_, _ *kb.Corpus, emit kblint.Emit) { emit(kblint.Problem{Page: "a"}) },
	)

	set, err := kblint.NewSet(rule, missing, base)
	if set == nil {
		t.Fatal(err)

		return
	}

	page := &kb.Page{Path: "b", Data: map[string]any{"id": "stable", "status": "wip"}}
	input := kbcheck.Input{
		Now:   &kb.Corpus{Pages: []*kb.Page{{Path: "a", Unreadable: "bad"}, page}},
		Pages: []string{"a"},
	}
	input.Schema = func() (kbcheck.Schema, error) { return schema(nil), nil }

	first, err := kbcheck.Run(set, input)
	if len(first.Findings) != 2 || len(first.Skipped) != 1 {
		t.Fatalf("report = %+v, error = %v", first, err)
	}

	page.Path = "c"
	input.Base = &kb.Corpus{}

	moved, err := kbcheck.Run(set, input)
	if err != nil || len(moved.Findings) != 2 || len(moved.Skipped) != 0 {
		t.Fatalf("moved = %+v, error = %v", moved, err)
	}

	if first.Findings[1].Fingerprint != moved.Findings[1].Fingerprint ||
		moved.Findings[1].Level != kblint.Advice {
		t.Fatalf("findings = %+v", moved.Findings)
	}

	input.Schema = func() (kbcheck.Schema, error) { return schema{{Rule: "unknown.rule"}}, nil }

	_, err = kbcheck.Run(set, input)
	if err == nil {
		t.Fatal("accepted an unknown schema rule")
	}
}
