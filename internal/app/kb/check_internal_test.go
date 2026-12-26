// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package kb

import (
	"errors"
	"io"
	"reflect"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/domain/kb"
	"go.tbhb.dev/afakt/internal/domain/kblint"
	builtin "go.tbhb.dev/afakt/internal/domain/kblint/rules"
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
		request := input(page, view)
		findings := run(t, set, request).Findings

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

//nolint:exhaustruct_v5 // The tests supply only the fields under inspection.
func input(pages ...*kb.Page) checkInput {
	return checkInput{
		now: &kb.Corpus{Pages: pages},
		schema: func() (Schema, error) {
			return schemaFunc(func(*kb.Page) []kblint.Failure { return nil }), nil
		},
	}
}

func run(t *testing.T, set *kblint.Set, request checkInput) kblint.Report {
	t.Helper()

	report, err := check(set, request)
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
		request.schema = func() (Schema, error) {
			return schemaFunc(func(page *kb.Page) []kblint.Failure {
				if page.Unreadable != "" {
					t.Error("schema checked unreadable page")
				}

				return nil
			}), nil
		}
		set := ruleSet(t, map[kblint.Name]kblint.Check{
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

//nolint:exhaustruct_v5 // The tests supply only the fields under inspection.
func selectionRules(t *testing.T) *kblint.Set {
	t.Helper()

	return ruleSet(t, map[kblint.Name]kblint.Check{
		"schema.check": kblint.SchemaCheck{},
		pageCheck:      kblint.PageCheck(emitProblem),
		"corpus.check": kblint.CorpusCheck(func(_ *kb.Page, corpus *kb.Corpus, emit kblint.Emit) {
			emit(kblint.Problem{Related: []kblint.Related{{Page: corpus.Pages[0].Path}}})
		}),
	})
}

// recorder counts the schemas of the workers, and keeps the pages that they saw.
type recorder struct {
	lock  sync.Mutex
	made  int
	pages []string
}

//nolint:ireturn // checkInput.schema returns this interface.
func (r *recorder) schema() (Schema, error) {
	r.lock.Lock()
	defer r.lock.Unlock()

	r.made++

	return schemaFunc(func(page *kb.Page) []kblint.Failure {
		r.lock.Lock()
		defer r.lock.Unlock()

		r.pages = append(r.pages, page.Path)

		//nolint:exhaustruct_v5 // The fake reports a problem without evidence.
		return []kblint.Failure{{Rule: "schema.check"}}
	}), nil
}

func (r *recorder) expect(t *testing.T, pages string) {
	t.Helper()
	slices.Sort(r.pages)

	if strings.Join(r.pages, "") != pages || r.made > len(r.pages) {
		t.Errorf("%d schemas checked %v, want %s", r.made, r.pages, pages)
	}
}

//nolint:exhaustruct_v5 // The tests supply only the fields under inspection.
func TestSelection(t *testing.T) {
	t.Parallel()

	request := input(&kb.Page{Path: "a"}, &kb.Page{Path: "b"}, &kb.Page{Path: "c"})
	seen := new(recorder)
	request.schema = seen.schema
	set := selectionRules(t)
	changed := func(page string) bool { return page == "b" }

	for _, row := range []struct {
		pages   []string
		changed func(string) bool
		want    string
		asked   string
	}{
		{[]string{"a"}, nil, "aaabc", "a"},
		{nil, nil, "aaabbbccc", "abc"},
		{nil, changed, "aabbbcc", "b"},
	} {
		request.pages, request.changed = row.pages, row.changed
		seen.made, seen.pages = 0, nil

		report := run(t, set, request)

		var paths strings.Builder
		for _, finding := range report.Findings {
			paths.WriteString(finding.Page)
		}

		if report.Pages != 3 || paths.String() != row.want {
			t.Fatalf("report = %+v", report)
		}

		seen.expect(t, row.asked)
	}
}

// All workers check a page at the same moment.
//
//nolint:paralleltest,exhaustruct_v5 // GOMAXPROCS is process-wide; tests set only relevant fields.
func TestEachWorkerHasItsOwnSchema(t *testing.T) {
	const workers = 8

	old := runtime.GOMAXPROCS(workers)

	t.Cleanup(func() { runtime.GOMAXPROCS(old) })

	var together sync.WaitGroup

	together.Add(workers)

	pages := make([]*kb.Page, workers)
	for index := range pages {
		pages[index] = &kb.Page{Path: strconv.Itoa(index)}
	}

	request := input(pages...)
	request.schema = func() (Schema, error) {
		busy := new(atomic.Bool)

		return schemaFunc(func(page *kb.Page) []kblint.Failure {
			if !busy.CompareAndSwap(false, true) {
				t.Errorf("page %s got a schema that another worker uses", page.Path)
			}

			together.Done()
			together.Wait()
			busy.Store(false)

			return nil
		}), nil
	}

	run(t, ruleSet(t, nil), request)
}

//nolint:exhaustruct_v5 // The tests supply only the fields under inspection.
func TestSchemaErrors(t *testing.T) {
	t.Parallel()

	set := ruleSet(t, map[kblint.Name]kblint.Check{pageCheck: kblint.PageCheck(emitProblem)})
	for _, row := range []struct {
		name        kblint.Name
		start, want error
	}{
		{"unknown.rule", nil, errRule},
		{pageCheck, nil, errRule},
		{"", io.ErrUnexpectedEOF, io.ErrUnexpectedEOF},
	} {
		request := input(&kb.Page{Path: "a"})
		request.schema = func() (Schema, error) {
			return schemaFunc(func(*kb.Page) []kblint.Failure {
				return []kblint.Failure{{Rule: row.name}}
			}), row.start
		}

		_, err := check(set, request)
		if !errors.Is(err, row.want) {
			t.Errorf("rule %q: error = %v, want %v", row.name, err, row.want)
		}
	}
}

//nolint:exhaustruct_v5 // The tests supply only the fields under inspection.
func TestEmpty(t *testing.T) {
	t.Parallel()

	report := run(t, ruleSet(t, nil), checkInput{now: &kb.Corpus{}})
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
	set := ruleSet(t, map[kblint.Name]kblint.Check{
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
