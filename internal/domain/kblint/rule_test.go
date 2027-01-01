// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package kblint_test

import (
	"errors"
	"slices"
	"testing"

	"go.tbhb.dev/afakt/internal/domain/kb"
	"go.tbhb.dev/afakt/internal/domain/kblint"
)

const (
	pathA = "a.md"
	ruleA = "page.a"
)

//nolint:exhaustruct_v5 // Tests set only the fields under inspection.
func rule(name kblint.Name) kblint.Rule {
	return kblint.Rule{
		Name: name, Level: kblint.Error, Summary: "summary", Why: "reason", Fix: "fix",
		Check: kblint.SchemaCheck{},
	}
}

func TestInvalidRules(t *testing.T) {
	t.Parallel()

	for name, change := range map[string]func(*kblint.Rule){
		"name":      func(r *kblint.Rule) { r.Name = "bad" },
		"check":     func(r *kblint.Rule) { r.Check = nil },
		"nil func":  func(r *kblint.Rule) { r.Check = kblint.PageCheck(nil) },
		"level":     func(r *kblint.Rule) { r.Level = "bad" },
		"summary":   func(r *kblint.Rule) { r.Summary = "" },
		"why":       func(r *kblint.Rule) { r.Why = "" },
		"fix":       func(r *kblint.Rule) { r.Fix = "" },
		"duplicate": func(r *kblint.Rule) { r.Name = "page.first" },
	} {
		first, other := rule("page.first"), rule("page.second")
		change(&other)

		set, err := kblint.NewSet(first, other)
		if set != nil || !errors.Is(err, kblint.ErrInvalidRule) {
			t.Errorf("%s: NewSet = %v, %v", name, set, err)
		}
	}
}

func TestSet(t *testing.T) {
	t.Parallel()

	first, last := rule("fault.score.first"), rule("fault.score.missing")

	last.Level = kblint.Advice
	last.Check = kblint.PageCheck(func(*kb.Page, kblint.Emit) {})

	set, err := kblint.NewSet(last, first)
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

	for scope, check := range map[kblint.Scope]kblint.Check{
		kblint.SchemaScope: kblint.SchemaCheck{},
		"page":             kblint.PageCheck(func(*kb.Page, kblint.Emit) {}),
		"corpus":           kblint.CorpusCheck(func(*kb.Page, *kb.Corpus, kblint.Emit) {}),
	} {
		if got := (kblint.Rule{Check: check}).Scope(); got != scope {
			t.Errorf("Scope = %q, want %q", got, scope)
		}
	}
}

//nolint:exhaustruct_v5 // Tests set only the fields under inspection.
func TestLevelOn(t *testing.T) {
	t.Parallel()

	descriptor := rule("page.check")

	wip := &kb.Page{
		Kind: kb.Kind{StatusKey: "x-afakt-guide-status"},
		Data: map[string]any{"x-afakt-guide-status": kb.WIP},
	}
	if descriptor.LevelOn(wip) != kblint.Error {
		t.Error("default rule level")
	}

	descriptor.Missing = true

	if descriptor.LevelOn(wip) != kblint.Advice ||
		descriptor.LevelOn(&kb.Page{Kind: wip.Kind}) != kblint.Error {
		t.Error("missing rule level")
	}
}

// Code that's gone blocks on every page but an unfinished or retired one.
//
//nolint:exhaustruct_v5 // Tests set only the fields under inspection.
func TestLevelOnGone(t *testing.T) {
	t.Parallel()

	for status, over := range map[string]bool{
		kb.WIP: true, "retired": true, "deprecated": true,
		"": false, "draft": false, "approved": false, "stable": false,
	} {
		page := &kb.Page{
			Kind: kb.Kind{StatusKey: "status"}, Data: map[string]any{"status": status},
		}
		gone, other := rule("page.gone"), rule("page.other")
		gone.Gone = true

		want := kblint.Error
		if over {
			want = kblint.Advice
		}

		if got := gone.LevelOn(page); got != want {
			t.Errorf("%q: got %q, want %q", status, got, want)
		}

		if got := other.LevelOn(page); got != kblint.Error {
			t.Errorf("%q: another rule got %q", status, got)
		}
	}
}

//nolint:exhaustruct_v5 // Tests set only the fields under inspection.
func finding(name kblint.Name, page string, start int) kblint.Finding {
	f := kblint.Finding{Rule: name}
	f.Page, f.At = page, kb.Span{Start: start, End: start}

	return f
}

func TestSort(t *testing.T) {
	t.Parallel()

	first, second := finding(ruleA, pathA, 0), finding(ruleA, pathA, 0)
	first.Message, second.Message = "a", "b"
	want := []kblint.Finding{
		first, second,
		finding("page.b", pathA, 0),
		finding(ruleA, pathA, 3),
		finding(ruleA, "b.md", 0),
	}
	findings := slices.Clone(want)
	slices.Reverse(findings)
	kblint.Sort(findings)

	if !slices.EqualFunc(findings, want, func(a, b kblint.Finding) bool {
		return a.Page == b.Page && a.At == b.At && a.Rule == b.Rule && a.Message == b.Message
	}) {
		t.Errorf("Sort order = %v", findings)
	}
}
