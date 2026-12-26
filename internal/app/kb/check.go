// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package kb

import (
	"errors"
	"fmt"
	"runtime"
	"slices"
	"sync"

	"go.tbhb.dev/afakt/internal/domain/kb"
	"go.tbhb.dev/afakt/internal/domain/kblint"
)

// checkInput supplies the full repository view and optional report selection.
type checkInput struct {
	now    *kb.Corpus
	schema func() (Schema, error) // Makes one for each worker that needs it.
	pages  []string

	// changed selects the pages for the schema rules without limiting the report.
	// If it's nil, pages selects them.
	changed func(page string) bool
}

// wantsSchema reports whether to check a page against its schema. A schema
// finding is always about its own page, so no other page needs one.
func (i checkInput) wantsSchema(page string) bool {
	if i.changed != nil {
		return i.changed(page)
	}

	return len(i.pages) == 0 || slices.Contains(i.pages, page)
}

// lazySchema gets a schema for the first page that needs one.
type lazySchema struct {
	input  checkInput
	schema Schema
}

func (l *lazySchema) check(page *kb.Page) ([]kblint.Failure, error) {
	if !l.input.wantsSchema(page.Path) {
		return nil, nil
	}

	if l.schema == nil {
		schema, err := l.input.schema()
		if err != nil {
			return nil, fmt.Errorf("initialize schema: %w", err)
		}

		l.schema = schema
	}

	return l.schema.Check(page), nil
}

// check applies the schema rules to the selected pages and all others to the full
// corpus, and then filters the report to the selected pages.
func check(set *kblint.Set, input checkInput) (kblint.Report, error) {
	findings, err := checkPages(set, input)
	if err != nil {
		return kblint.Report{}, err
	}

	kblint.Sort(findings)

	return kblint.Report{
		Pages: len(input.now.Pages),
		Findings: slices.DeleteFunc(findings, func(f kblint.Finding) bool {
			return !touches(f, input.pages)
		}),
	}, nil
}

func touches(f kblint.Finding, pages []string) bool {
	return len(pages) == 0 || slices.Contains(pages, f.Page) ||
		slices.ContainsFunc(f.Related, func(r kblint.Related) bool {
			return slices.Contains(pages, r.Page)
		})
}

// errRule indicates a failure to associate evidence with a declared rule.
var errRule = errors.New("invalid check rule")

func checkPages(set *kblint.Set, input checkInput) ([]kblint.Finding, error) {
	workers := min(runtime.GOMAXPROCS(0), maxWorkers, len(input.now.Pages))
	results := make([][]kblint.Finding, len(input.now.Pages))
	errs := make([]error, workers)

	var group sync.WaitGroup
	for worker := range workers {
		group.Go(func() {
			schema := &lazySchema{input: input, schema: nil}

			for i := worker; i < len(results); i += workers {
				results[i], errs[worker] = checkPage(set, input, input.now.Pages[i], schema)
				if errs[worker] != nil {
					return
				}
			}
		})
	}

	group.Wait()

	return slices.Concat(results...), errors.Join(errs...)
}

func finding(rule kblint.Rule, page *kb.Page, p kblint.Problem) kblint.Finding {
	return kblint.Finding{Rule: rule.Name, Level: rule.LevelOn(page), Problem: p}
}

func checkPage(
	set *kblint.Set,
	input checkInput,
	page *kb.Page,
	schema *lazySchema,
) ([]kblint.Finding, error) {
	var findings []kblint.Finding

	emit := func(r kblint.Rule) kblint.Emit {
		return func(p kblint.Problem) {
			p.Page = page.Path
			findings = append(findings, finding(r, page, p))
		}
	}

	if page.Unreadable != "" {
		rule, ok := set.Get("page.unreadable")
		if !ok {
			return nil, fmt.Errorf("%w: page.unreadable", errRule)
		}

		//nolint:exhaustruct_v5 // An unreadable page has no parsed location.
		emit(rule)(kblint.Problem{Message: page.Unreadable})

		return findings, nil
	}

	failures, err := schema.check(page)
	if err != nil {
		return nil, err
	}

	for _, failure := range failures {
		rule, ok := set.Get(failure.Rule)
		if !ok || rule.Scope() != kblint.SchemaScope {
			return nil, fmt.Errorf("%w: %q", errRule, failure.Rule)
		}

		emit(rule)(failure.Problem)
	}

	pageRules(set, input, page, emit)

	return findings, nil
}

func pageRules(
	set *kblint.Set, input checkInput, page *kb.Page, emit func(kblint.Rule) kblint.Emit,
) {
	for _, rule := range set.All() {
		switch evaluate := rule.Check.(type) {
		case kblint.PageCheck:
			evaluate(page, emit(rule))
		case kblint.CorpusCheck:
			evaluate(page, input.now, emit(rule))
		case kblint.SchemaCheck:
			// Evaluated separately.
		}
	}
}
