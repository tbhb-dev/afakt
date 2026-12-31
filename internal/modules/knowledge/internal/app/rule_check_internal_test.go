// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"errors"
	"testing"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/modules/knowledge/internal/domain"
	"go.tbhb.dev/afakt/internal/modules/knowledge/internal/domain/lint"
)

//nolint:exhaustruct_v5 // The fixtures supply only citation and snapshot metadata.
func TestCitationViews(t *testing.T) {
	t.Parallel()

	const (
		name    = "rule.invalid-citation"
		typeKey = "type"
	)

	set, err := lint.NewSet(lint.All()...)
	if err != nil {
		t.Fatal(err)
	}

	rapid.Check(t, func(check *rapid.T) {
		ruleID := rapid.StringMatching(`topic-[0-9]{3}`).Draw(check, "ID")
		page := &domain.Page{Path: "guide.md", Citations: []domain.Citation{{ID: ruleID}}}
		active := &domain.Page{Path: "docs/src/rules/topic.yaml", Data: map[string]any{
			typeKey: "Rules", "x-afakt-rules": map[string]any{ruleID: map[string]any{}},
		}}
		retired := &domain.Page{Path: active.Path, Data: map[string]any{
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
	event string, active, index, worktree, retired *domain.Page,
) (*domain.Page, *domain.Page) {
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
	t *testing.T, check *rapid.T, set *lint.Set, name lint.Name,
	page, active, index, worktree *domain.Page,
) {
	t.Helper()

	views := rapid.Permutation([]*domain.Page{active, index, worktree}).Draw(check, "views")
	for _, view := range views {
		findings := run(t, set, page, view)

		if (len(findings) == 0) != (view == active) ||
			len(findings) > 0 && (len(findings) != 1 || findings[0].Rule != name) {
			check.Fatalf("view %v: %+v", view.Data, findings)
		}
	}
}

const pageCheck = "page.check"

type schemaFunc func(*domain.Page) []lint.Failure

func (schemaFunc) Kind(*domain.Page) domain.Kind { return domain.Kind{StatusKey: ""} }

func (schemaFunc) Relations() []string { return nil }

func (f schemaFunc) Check(page *domain.Page) []lint.Failure { return f(page) }

//nolint:exhaustruct_v5 // The tests supply only the fields under inspection.
func ruleSet(t *testing.T, checks map[lint.Name]lint.Check) *lint.Set {
	t.Helper()

	descriptors := make([]lint.Rule, 0, len(checks))
	for name, check := range checks {
		descriptors = append(descriptors, lint.Rule{
			Name: name, Level: lint.Error, Check: check,
			Summary: "summary", Why: "reason", Fix: "fix",
		})
	}

	set, err := lint.NewSet(descriptors...)
	if err != nil || set == nil {
		t.Fatal(err)

		return &lint.Set{}
	}

	return set
}

func pagesAt(paths ...string) []*domain.Page {
	pages := make([]*domain.Page, len(paths))
	for index, path := range paths {
		pages[index] = new(domain.Page)
		pages[index].Path = path
	}

	return pages
}

// failureOf reports a problem without evidence.
func failureOf(rule lint.Name) []lint.Failure {
	failures := make([]lint.Failure, 1)
	failures[0].Rule = rule

	return failures
}

func run(t *testing.T, set *lint.Set, pages ...*domain.Page) []lint.Finding {
	t.Helper()

	findings, err := loaded{
		corpus: &domain.Corpus{Pages: pages, SitePages: nil, Files: nil}, rules: set,
		relations: nil, failures: make([][]lint.Failure, len(pages)),
	}.check()
	if err != nil {
		t.Fatal(err)
	}

	return findings
}

func emitProblem(_ *domain.Page, emit lint.Emit) {
	var problem lint.Problem

	emit(problem)
}

// No rule but page.unreadable looks at an unreadable page.
func TestUnreadable(t *testing.T) {
	t.Parallel()

	const message = "invalid frontmatter"

	pages := pagesAt("bad.md", "good.md")
	pages[0].Unreadable = message
	set := ruleSet(t, map[lint.Name]lint.Check{
		unreadable: lint.SchemaCheck{},
		pageCheck:  lint.PageCheck(emitProblem),
	})

	got := run(t, set, pages...)
	if len(got) != 2 || got[0].Rule != unreadable || got[0].Page != "bad.md" ||
		got[0].Message != message || got[1].Rule != pageCheck || got[1].Page != "good.md" {
		t.Errorf("got %+v", got)
	}
}

func TestUnknownRule(t *testing.T) {
	t.Parallel()

	corpus := &domain.Corpus{Pages: pagesAt("a"), SitePages: nil, Files: nil}
	failures := [][]lint.Failure{failureOf("unknown.rule")}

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

	var item lint.Finding

	item.Page, item.Related = "a", make([]lint.Related, 1)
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
