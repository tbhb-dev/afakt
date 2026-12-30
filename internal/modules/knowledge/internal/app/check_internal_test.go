// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"errors"
	"testing"

	"pgregory.net/rapid"

	kb "go.tbhb.dev/afakt/internal/modules/knowledge/internal/domain"
	kblint "go.tbhb.dev/afakt/internal/modules/knowledge/internal/domain/lint"
	builtin "go.tbhb.dev/afakt/internal/modules/knowledge/internal/domain/lint/rules"
)

//nolint:exhaustruct_v5 // The fixtures supply only citation and snapshot metadata.
func TestCitationViews(t *testing.T) {
	t.Parallel()

	const (
		name    = "rule.invalid-citation"
		typeKey = "type"
	)

	set, err := kblint.NewSet(builtin.All()...)
	if err != nil {
		t.Fatal(err)
	}

	rapid.Check(t, func(check *rapid.T) {
		ruleID := rapid.StringMatching(`topic-[0-9]{3}`).Draw(check, "ID")
		page := &kb.Page{Path: "guide.md", Citations: []kb.Citation{{ID: ruleID}}}
		active := &kb.Page{Path: "docs/src/rules/topic.yaml", Data: map[string]any{
			typeKey: "Rules", "x-afakt-rules": map[string]any{ruleID: map[string]any{}},
		}}
		retired := &kb.Page{Path: active.Path, Data: map[string]any{
			typeKey: "Rules", "x-afakt-retired-rules": []any{ruleID},
		}}
		index, worktree := active, retired

		events := rapid.SliceOfN(rapid.SampledFrom([]string{"stage", "restore", "retire"}), 0, 8).
			Draw(check, "events")
		for _, event := range append([]string{"read"}, events...) {
			index, worktree = stepCitationView(event, active, index, worktree, retired)
			checkCitationViews(t, check, set, name, page, active, index, worktree)
		}
	})
}

func stepCitationView(
	event string, active, index, worktree, retired *kb.Page,
) (*kb.Page, *kb.Page) {
	switch event {
	case "stage":
		return worktree, worktree
	case "restore":
		return index, active
	case "retire":
		return index, retired
	default:
		return index, worktree
	}
}

func checkCitationViews(
	t *testing.T, check *rapid.T, set *kblint.Set, name kblint.Name,
	page, active, index, worktree *kb.Page,
) {
	t.Helper()

	views := rapid.Permutation([]*kb.Page{active, index, worktree}).Draw(check, "views")
	for _, view := range views {
		findings := run(t, set, page, view)

		if (len(findings) == 0) != (view == active) ||
			len(findings) > 0 && (len(findings) != 1 || findings[0].Rule != name) {
			check.Fatalf("view %v: %+v", view.Data, findings)
		}
	}
}

const pageCheck = "page.check"

type schemaFunc func(*kb.Page) []kblint.Failure

func (schemaFunc) Kind(*kb.Page) kb.Kind { return kb.Kind{StatusKey: ""} }

func (schemaFunc) Relations() []string { return nil }

func (f schemaFunc) Check(page *kb.Page) []kblint.Failure { return f(page) }

//nolint:exhaustruct_v5 // The tests supply only the fields under inspection.
func ruleSet(t *testing.T, checks map[kblint.Name]kblint.Check) *kblint.Set {
	t.Helper()

	descriptors := make([]kblint.Rule, 0, len(checks))
	for name, check := range checks {
		descriptors = append(descriptors, kblint.Rule{
			Name: name, Level: kblint.Error, Check: check,
			Summary: "summary", Why: "reason", Fix: "fix",
		})
	}

	set, err := kblint.NewSet(descriptors...)
	if err != nil || set == nil {
		t.Fatal(err)

		return &kblint.Set{}
	}

	return set
}

func pagesAt(paths ...string) []*kb.Page {
	pages := make([]*kb.Page, len(paths))
	for index, path := range paths {
		pages[index] = new(kb.Page)
		pages[index].Path = path
	}

	return pages
}

// failureOf reports a problem without evidence.
func failureOf(rule kblint.Name) []kblint.Failure {
	failures := make([]kblint.Failure, 1)
	failures[0].Rule = rule

	return failures
}

func run(t *testing.T, set *kblint.Set, pages ...*kb.Page) []kblint.Finding {
	t.Helper()

	findings, err := loaded{
		corpus: &kb.Corpus{Pages: pages, SitePages: nil, Files: nil}, rules: set,
		relations: nil, failures: make([][]kblint.Failure, len(pages)),
	}.check()
	if err != nil {
		t.Fatal(err)
	}

	return findings
}

func emitProblem(_ *kb.Page, emit kblint.Emit) {
	var problem kblint.Problem

	emit(problem)
}

// No rule but page.unreadable looks at an unreadable page.
func TestUnreadable(t *testing.T) {
	t.Parallel()

	const message = "invalid frontmatter"

	pages := pagesAt("bad.md", "good.md")
	pages[0].Unreadable = message
	set := ruleSet(t, map[kblint.Name]kblint.Check{
		unreadable: kblint.SchemaCheck{},
		pageCheck:  kblint.PageCheck(emitProblem),
	})

	got := run(t, set, pages...)
	if len(got) != 2 || got[0].Rule != unreadable || got[0].Page != "bad.md" ||
		got[0].Message != message || got[1].Rule != pageCheck || got[1].Page != "good.md" {
		t.Errorf("got %+v", got)
	}
}

func TestUnknownRule(t *testing.T) {
	t.Parallel()

	corpus := &kb.Corpus{Pages: pagesAt("a"), SitePages: nil, Files: nil}
	failures := [][]kblint.Failure{failureOf("unknown.rule")}

	_, err := loaded{
		corpus: corpus, rules: ruleSet(t, nil), relations: nil, failures: failures,
	}.check()
	if !errors.Is(err, errRule) {
		t.Errorf("got %v", err)
	}
}

// A selected page also gets the findings of others that lead to it.
func TestTouches(t *testing.T) {
	t.Parallel()

	var item kblint.Finding

	item.Page, item.Related = "a", make([]kblint.Related, 1)
	item.Related[0].Page = "b"

	for page, want := range map[string]bool{"a": true, "b": true, "c": false} {
		if touches(item, []string{page}) != want {
			t.Errorf("%s: want %t", page, want)
		}
	}

	if !touches(item, nil) {
		t.Error("no selection: left out")
	}
}
