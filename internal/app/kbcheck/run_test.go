// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package kbcheck_test

import (
	"errors"
	"io"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/app/kbcheck"
	"go.tbhb.dev/afakt/internal/domain/kb"
	"go.tbhb.dev/afakt/internal/domain/kblint"
)

const (
	guide     = "Guide"
	pageCheck = "page.check"
)

type schemaFunc func(*kb.Page) []kbcheck.Failure

func (f schemaFunc) Check(page *kb.Page) []kbcheck.Failure { return f(page) }

//nolint:exhaustruct_v5 // The tests supply only the fields under inspection.
func rules(t *testing.T, checks map[kblint.Name]kblint.Check, types ...string) *kblint.Set {
	t.Helper()

	descriptors := make([]kblint.Rule, 0, len(checks))
	for name, check := range checks {
		descriptors = append(descriptors, kblint.Rule{
			Name: name, Level: kblint.Error, Check: check, Types: types,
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

//nolint:exhaustruct_v5 // The tests supply only the fields under inspection.
func input(pages ...*kb.Page) kbcheck.Input {
	return kbcheck.Input{
		Now: &kb.Corpus{Pages: pages},
		Schema: func() (kbcheck.Schema, error) {
			return schemaFunc(func(*kb.Page) []kbcheck.Failure { return nil }), nil
		},
	}
}

func run(t *testing.T, set *kblint.Set, request kbcheck.Input) kblint.Report {
	t.Helper()

	report, err := kbcheck.Run(set, request)
	if err != nil {
		t.Fatal(err)
	}

	return report
}

//nolint:exhaustruct_v5 // The fake reports a problem without evidence.
func emitProblem(_ *kb.Page, emit kblint.Emit) { emit(kblint.Problem{}) }

//nolint:exhaustruct_v5 // The tests supply only the fields under inspection.
func TestUnreadable(t *testing.T) {
	t.Parallel()

	for _, message := range []string{"invalid frontmatter", "page exceeds 1 MiB"} {
		request := input(&kb.Page{Path: "bad.md", Unreadable: message}, &kb.Page{Path: "good.md"})
		request.Schema = func() (kbcheck.Schema, error) {
			return schemaFunc(func(page *kb.Page) []kbcheck.Failure {
				if page.Unreadable != "" {
					t.Error("schema checked unreadable page")
				}

				return nil
			}), nil
		}
		set := rules(t, map[kblint.Name]kblint.Check{
			"page.unreadable": kblint.SchemaCheck{},
			pageCheck:         kblint.PageCheck(emitProblem),
		})

		report := run(t, set, request)
		if len(report.Findings) != 2 || report.Findings[0].Rule != "page.unreadable" ||
			report.Findings[0].Page != "bad.md" || report.Findings[0].Message != message ||
			report.Findings[1].Page != "good.md" {
			t.Fatalf("report = %+v", report)
		}
	}
}

type files struct{}

func (files) Has(path string) bool { return path == "exists" }

//nolint:exhaustruct_v5 // The tests supply only the fields under inspection.
func selectionRules(t *testing.T) *kblint.Set {
	t.Helper()

	return rules(t, map[kblint.Name]kblint.Check{
		"schema.check": kblint.SchemaCheck{},
		pageCheck:      kblint.PageCheck(emitProblem),
		"corpus.check": kblint.CorpusCheck(func(_ *kb.Page, corpus *kb.Corpus, emit kblint.Emit) {
			emit(kblint.Problem{Related: []kblint.Related{{Page: corpus.Pages[0].Path}}})
		}),
		"files.check": kblint.FilesCheck(func(_ *kb.Page, view kb.Files, emit kblint.Emit) {
			if view.Has("exists") {
				emit(kblint.Problem{})
			}
		}),
		"base.check": kblint.BaseCheck(func(now, base *kb.Corpus, emit kblint.Emit) {
			for _, page := range slices.Concat(now.Pages, base.Pages) {
				emit(kblint.Problem{Page: page.Path, Related: []kblint.Related{{Page: "a"}}})
			}
		}),
	}, guide)
}

//nolint:exhaustruct_v5 // The tests supply only the fields under inspection.
func TestSelectionAndTypes(t *testing.T) {
	t.Parallel()

	typed := func(path, kind string) *kb.Page {
		return &kb.Page{Path: path, Data: map[string]any{"type": kind}}
	}
	request := input(typed("a", guide), typed("b", guide), typed("c", "Other"))
	request.Pages, request.Files = []string{"a"}, files{}
	request.Schema = func() (kbcheck.Schema, error) {
		return schemaFunc(func(*kb.Page) []kbcheck.Failure {
			return []kbcheck.Failure{{Rule: "schema.check"}}
		}), nil
	}
	set := selectionRules(t)

	base := &kb.Corpus{Pages: []*kb.Page{typed("d", guide), typed("e", "Other")}}
	for _, row := range []struct {
		base    *kb.Corpus
		pages   []string
		want    string
		skipped []kblint.Scope
	}{
		{nil, []string{"a"}, "aaaab", []kblint.Scope{kblint.BaseScope}},
		{base, []string{"a"}, "aaaaabbd", nil},
		{base, nil, "aaaaabbbbbd", nil},
	} {
		request.Base, request.Pages = row.base, row.pages

		report := run(t, set, request)

		var paths strings.Builder
		for _, finding := range report.Findings {
			paths.WriteString(finding.Page)
		}

		if report.Pages != 3 || paths.String() != row.want ||
			!slices.Equal(report.Skipped, row.skipped) {
			t.Fatalf("report = %+v", report)
		}
	}
}

//nolint:exhaustruct_v5 // The tests supply only the fields under inspection.
func TestSchemaErrors(t *testing.T) {
	t.Parallel()

	set := rules(t, map[kblint.Name]kblint.Check{pageCheck: kblint.PageCheck(emitProblem)})
	for _, row := range []struct {
		name        kblint.Name
		start, want error
	}{
		{"unknown.rule", nil, kbcheck.ErrRule},
		{pageCheck, nil, kbcheck.ErrRule},
		{"", io.ErrUnexpectedEOF, io.ErrUnexpectedEOF},
	} {
		request := input(&kb.Page{Path: "a"})
		request.Schema = func() (kbcheck.Schema, error) {
			return schemaFunc(func(*kb.Page) []kbcheck.Failure {
				return []kbcheck.Failure{{Rule: row.name}}
			}), row.start
		}

		_, err := kbcheck.Run(set, request)
		if !errors.Is(err, row.want) {
			t.Errorf("rule %q: error = %v, want %v", row.name, err, row.want)
		}
	}
}

//nolint:exhaustruct_v5 // The tests supply only the fields under inspection.
func TestEmpty(t *testing.T) {
	t.Parallel()

	report := run(t, rules(t, nil), kbcheck.Input{Now: &kb.Corpus{}, Base: &kb.Corpus{}})
	if !reflect.DeepEqual(report, kblint.Report{}) {
		t.Fatalf("report = %+v", report)
	}
}

//nolint:paralleltest,exhaustruct_v5 // GOMAXPROCS is process-wide; tests set only relevant fields.
func TestWorkerOrder(t *testing.T) {
	pages := []*kb.Page{
		{Path: "a"},
		{Path: "b"},
		{Path: "c"},
		{Path: "d"},
		{Path: "e"},
		{Path: "f"},
		{Path: "g"},
		{Path: "h"},
	}

	problems := []kblint.Problem{
		{Key: "b", Got: "a"},
		{Key: "a", Got: "b"},
		{Key: "a", Got: "a", At: kb.Span{End: 2}},
		{Key: "a", Got: "a", At: kb.Span{End: 1}},
	}
	set := rules(t, map[kblint.Name]kblint.Check{
		pageCheck: kblint.PageCheck(func(_ *kb.Page, emit kblint.Emit) {
			for _, problem := range problems {
				emit(problem)
			}
		}),
	})
	request := input(pages...)

	old := runtime.GOMAXPROCS(1)

	t.Cleanup(func() { runtime.GOMAXPROCS(old) })

	first := run(t, set, request)

	runtime.GOMAXPROCS(8)
	slices.Reverse(problems)

	second := run(t, set, request)

	if len(first.Findings) != 32 || !reflect.DeepEqual(first, second) {
		t.Fatalf("reports differ: %+v, %+v", first, second)
	}
}

//nolint:exhaustruct_v5 // Only the relevant fields are supplied.
func TestSelectionFingerprint(t *testing.T) {
	t.Parallel()

	request := input(&kb.Page{Path: "a"}, &kb.Page{Path: "b"})
	set := rules(t, map[kblint.Name]kblint.Check{pageCheck: kblint.PageCheck(emitProblem)})
	all := run(t, set, request)
	request.Pages = []string{"b"}

	selected := run(t, set, request)
	if len(all.Findings) != 2 || len(selected.Findings) != 1 ||
		!reflect.DeepEqual(all.Findings[1], selected.Findings[0]) {
		t.Fatalf("selection changed findings: all=%+v selected=%+v", all, selected)
	}
}
