// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package lint_test

import (
	"errors"
	"slices"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/knowledge/internal/domain"
	"go.tbhb.dev/afakt/internal/modules/knowledge/internal/domain/lint"
)

const (
	pathA = "a.md"
	ruleA = "page.a"
)

//nolint:exhaustruct_v5 // Tests set only the fields under inspection.
func rule(name lint.Name) lint.Rule {
	return lint.Rule{
		Name: name, Level: lint.Error, Summary: "summary", Why: "reason", Fix: "fix",
		Check: lint.SchemaCheck{},
	}
}

func TestInvalidRules(t *testing.T) {
	t.Parallel()

	for name, change := range map[string]func(*lint.Rule){
		"name":      func(r *lint.Rule) { r.Name = "bad" },
		"check":     func(r *lint.Rule) { r.Check = nil },
		"nil func":  func(r *lint.Rule) { r.Check = lint.PageCheck(nil) },
		"level":     func(r *lint.Rule) { r.Level = "bad" },
		"summary":   func(r *lint.Rule) { r.Summary = "" },
		"why":       func(r *lint.Rule) { r.Why = "" },
		"fix":       func(r *lint.Rule) { r.Fix = "" },
		"duplicate": func(r *lint.Rule) { r.Name = "page.first" },
	} {
		first, other := rule("page.first"), rule("page.second")
		change(&other)

		set, err := lint.NewSet(first, other)
		if set != nil || !errors.Is(err, lint.ErrInvalidRule) {
			t.Errorf("%s: NewSet = %v, %v", name, set, err)
		}
	}
}

func TestSet(t *testing.T) {
	t.Parallel()

	first, last := rule("fault.score.first"), rule("fault.score.missing")

	last.Level = lint.Advice
	last.Check = lint.PageCheck(func(*domain.Page, lint.Emit) {})

	set, err := lint.NewSet(last, first)
	if err != nil || set == nil {
		t.Fatal(err)

		return
	}

	all := set.All()
	if len(all) != 2 || all[0].Name != first.Name || all[1].Name != last.Name {
		t.Fatalf("All = %v", all)
	}

	if got, ok := set.Get(last.Name); !ok || got.Name != last.Name {
		t.Errorf("Get(%q) = %v, %v", last.Name, got, ok)
	}

	if _, ok := set.Get("page.unknown"); ok {
		t.Error("unknown name resolved")
	}
}

//nolint:exhaustruct_v5 // Only the check defines its scope.
func TestScope(t *testing.T) {
	t.Parallel()

	for scope, check := range map[lint.Scope]lint.Check{
		lint.SchemaScope: lint.SchemaCheck{},
		"page":           lint.PageCheck(func(*domain.Page, lint.Emit) {}),
		"corpus":         lint.CorpusCheck(func(*domain.Page, *domain.Corpus, lint.Emit) {}),
	} {
		if got := (lint.Rule{Check: check}).Scope(); got != scope {
			t.Errorf("Scope = %q, want %q", got, scope)
		}
	}
}

//nolint:exhaustruct_v5 // Tests set only the fields under inspection.
func TestLevelOn(t *testing.T) {
	t.Parallel()

	descriptor := rule("page.check")

	wip := &domain.Page{
		Kind: domain.Kind{StatusKey: "x-afakt-guide-status"},
		Data: map[string]any{"x-afakt-guide-status": domain.WIP},
	}
	if descriptor.LevelOn(wip) != lint.Error {
		t.Error("default rule level")
	}

	descriptor.Missing = true

	if descriptor.LevelOn(wip) != lint.Advice ||
		descriptor.LevelOn(&domain.Page{Kind: wip.Kind}) != lint.Error {
		t.Error("missing rule level")
	}
}

// Code that's gone blocks on every page but an unfinished or retired one.
//
//nolint:exhaustruct_v5 // Tests set only the fields under inspection.
func TestLevelOnGone(t *testing.T) {
	t.Parallel()

	for status, over := range map[string]bool{
		domain.WIP: true, "retired": true, "deprecated": true,
		"": false, "draft": false, "approved": false, "stable": false,
	} {
		page := &domain.Page{
			Kind: domain.Kind{StatusKey: "status"}, Data: map[string]any{"status": status},
		}
		gone, other := rule("page.gone"), rule("page.other")
		gone.Gone = true

		want := lint.Error
		if over {
			want = lint.Advice
		}

		if got := gone.LevelOn(page); got != want {
			t.Errorf("%q: got %q, want %q", status, got, want)
		}

		if got := other.LevelOn(page); got != lint.Error {
			t.Errorf("%q: another rule got %q", status, got)
		}
	}
}

//nolint:exhaustruct_v5 // Tests set only the fields under inspection.
func finding(name lint.Name, page string, start int) lint.Finding {
	f := lint.Finding{Rule: name}
	f.Page, f.At = page, domain.Span{Start: start, End: start}

	return f
}

func TestSort(t *testing.T) {
	t.Parallel()

	first, second := finding(ruleA, pathA, 0), finding(ruleA, pathA, 0)
	first.Message, second.Message = "a", "b"
	want := []lint.Finding{
		first, second,
		finding("page.b", pathA, 0),
		finding(ruleA, pathA, 3),
		finding(ruleA, "b.md", 0),
	}
	findings := slices.Clone(want)
	slices.Reverse(findings)
	lint.Sort(findings)

	if !slices.EqualFunc(findings, want, func(a, b lint.Finding) bool {
		return a.Page == b.Page && a.At == b.At && a.Rule == b.Rule && a.Message == b.Message
	}) {
		t.Errorf("Sort order = %v", findings)
	}
}
