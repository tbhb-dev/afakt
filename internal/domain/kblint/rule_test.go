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
	oldName = "page.old"
	pathA   = "a.md"
	ruleA   = "page.a"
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
		"alias":     func(r *kblint.Rule) { r.Replaces = []kblint.Name{"invalid"} },
		"replaced":  func(r *kblint.Rule) { r.Name = oldName },
	} {
		first, other := rule("page.first"), rule("page.second")
		first.Replaces = []kblint.Name{oldName}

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
	last.Replaces = []kblint.Name{oldName}

	set, err := kblint.NewSet(last, first)
	if err != nil || set == nil {
		t.Fatal(err)

		return
	}

	all := set.All()
	if len(all) != 2 || all[0].Name != first.Name || all[1].Name != last.Name {
		t.Fatalf("All = %v", all)
	}

	if got, ok := set.Get(oldName); !ok || got.Name != last.Name {
		t.Errorf("Get(%q) = %v, %v", oldName, got, ok)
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
		"files":            kblint.FilesCheck(func(*kb.Page, kb.Files, kblint.Emit) {}),
		kblint.BaseScope:   kblint.BaseCheck(func(*kb.Corpus, *kb.Corpus, kblint.Emit) {}),
	} {
		if got := (kblint.Rule{Check: check}).Scope(); got != scope {
			t.Errorf("Scope = %q, want %q", got, scope)
		}
	}
}

//nolint:exhaustruct_v5 // Tests set only the fields under inspection.
func TestLevelAndType(t *testing.T) {
	t.Parallel()

	const guide = "Guide"

	descriptor := rule("page.check")

	wip := &kb.Page{
		Kind: kb.Kind{StatusKey: "x-afakt-guide-status"},
		Data: map[string]any{"x-afakt-guide-status": kb.WIP},
	}
	if descriptor.LevelOn(wip) != kblint.Error || !descriptor.AppliesTo(guide) {
		t.Error("unrestricted rule")
	}

	descriptor.Missing, descriptor.Types = true, []string{guide}

	if descriptor.LevelOn(wip) != kblint.Advice ||
		descriptor.LevelOn(&kb.Page{Kind: wip.Kind}) != kblint.Error ||
		descriptor.LevelOn(nil) != kblint.Error {
		t.Error("missing rule level")
	}

	if !descriptor.AppliesTo(guide) || descriptor.AppliesTo("Other") {
		t.Error("restricted rule type")
	}
}

//nolint:exhaustruct_v5 // Tests set only the fields under inspection.
func finding(name kblint.Name, page string, start int) kblint.Finding {
	f := kblint.Finding{Rule: name}
	f.Page, f.At = page, kb.Span{Start: start, End: start}

	return f
}

func fingerprint(page *kb.Page, peers ...*kb.Page) string {
	corpus := &kb.Corpus{Pages: append([]*kb.Page{page}, peers...), SitePages: nil}
	findings := []kblint.Finding{finding(ruleA, page.Path, len(page.Source))}
	kblint.Stamp(findings, corpus)

	return findings[0].Fingerprint
}

//nolint:exhaustruct_v5 // Tests set only the fields under inspection.
func TestFingerprint(t *testing.T) {
	t.Parallel()

	page := &kb.Page{Path: pathA, Data: map[string]any{"x-afakt-id": "one"}}
	original := fingerprint(page)

	page.Source = []byte("unrelated text")
	edited := fingerprint(page)

	page.Path = "b.md"
	if edited != original || fingerprint(page) != original {
		t.Error("editing or moving a unique ID changed fingerprint")
	}

	peer := &kb.Page{Path: "c.md", Data: page.Data}

	duplicate := fingerprint(page, peer)

	page.Data = nil
	if fingerprint(page) != duplicate || duplicate == original {
		t.Error("duplicate and missing IDs must use the path")
	}

	page.Path = "d.md"
	if fingerprint(page) == duplicate {
		t.Error("moving an unnamed page preserved fingerprint")
	}
}

func TestStamp(t *testing.T) {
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
	kblint.Stamp(findings, &kb.Corpus{Pages: nil, SitePages: nil})

	if !slices.EqualFunc(findings, want, func(a, b kblint.Finding) bool {
		return a.Page == b.Page && a.At == b.At && a.Rule == b.Rule && a.Message == b.Message
	}) {
		t.Errorf("Stamp order = %v", findings)
	}

	if findings[0].Fingerprint == "" || findings[0].Fingerprint == findings[1].Fingerprint {
		t.Error("equal problems need distinct fingerprints")
	}
}

func TestEvidenceFingerprint(t *testing.T) {
	t.Parallel()

	original := finding(ruleA, pathA, 0)
	original.Key, original.Got = "title", "empty"
	otherKey, otherGot := original, original
	otherKey.Key, otherGot.Got = "id", "wrong"
	corpus := &kb.Corpus{Pages: nil, SitePages: nil}
	first := []kblint.Finding{original}
	kblint.Stamp(first, corpus)

	for _, other := range []kblint.Finding{otherKey, otherGot} {
		candidates := []kblint.Finding{other}
		kblint.Stamp(candidates, corpus)

		if candidates[0].Fingerprint == first[0].Fingerprint {
			t.Errorf("changed evidence kept fingerprint: %+v", other)
		}
	}
}
