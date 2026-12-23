// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package kbcheck evaluates knowledge base rules against a repository view.
package kbcheck

import (
	"errors"
	"fmt"
	"runtime"
	"slices"
	"sync"

	"go.tbhb.dev/afakt/internal/domain/kb"
	"go.tbhb.dev/afakt/internal/domain/kblint"
)

// Schema evaluates the schema rules for one page.
type Schema interface {
	Check(page *kb.Page) []Failure
}

// Failure associates schema evidence with its declared rule.
type Failure struct {
	kblint.Problem

	Rule kblint.Name
}

// Input supplies the full repository views and optional report selection.
type Input struct {
	Now, Base *kb.Corpus
	Files     kb.Files
	Schema    func() (Schema, error)
	Pages     []string
}

// Run checks the full corpus before filtering the report to selected pages.
func Run(set *kblint.Set, input Input) (kblint.Report, error) {
	findings, err := checkPages(set, input)
	if err != nil {
		return kblint.Report{}, err
	}

	var report kblint.Report

	report.Pages = len(input.Now.Pages)
	if input.Base == nil {
		report.Skipped = []kblint.Scope{kblint.BaseScope}
	} else {
		findings = append(findings, checkBase(set, input)...)
	}

	kblint.Stamp(findings, input.Now)
	report.Findings = slices.DeleteFunc(
		findings,
		func(f kblint.Finding) bool { return !touches(f, input.Pages) },
	)

	return report, nil
}

func checkBase(set *kblint.Set, input Input) []kblint.Finding {
	var findings []kblint.Finding

	for _, rule := range set.All() {
		check, ok := rule.Check.(kblint.BaseCheck)
		if !ok {
			continue
		}

		check(input.Now, input.Base, func(problem kblint.Problem) {
			page := input.Now.At(problem.Page)
			if page == nil {
				page = input.Base.At(problem.Page)
			}

			if (page == nil && rule.AppliesTo("")) ||
				(page != nil && page.Unreadable == "" && rule.AppliesTo(page.Type())) {
				findings = append(findings, finding(rule, page, problem))
			}
		})
	}

	return findings
}

func touches(f kblint.Finding, pages []string) bool {
	return len(pages) == 0 || slices.Contains(pages, f.Page) ||
		slices.ContainsFunc(f.Related, func(r kblint.Related) bool {
			return slices.Contains(pages, r.Page)
		})
}

const maxWorkers = 8

// ErrRule indicates a failure to associate evidence with a declared rule.
var ErrRule = errors.New("invalid check rule")

func checkPages(set *kblint.Set, input Input) ([]kblint.Finding, error) {
	workers := min(runtime.GOMAXPROCS(0), maxWorkers, len(input.Now.Pages))
	results := make([][]kblint.Finding, len(input.Now.Pages))
	errs := make([]error, workers)

	var group sync.WaitGroup
	for worker := range workers {
		group.Go(func() {
			schema, err := input.Schema()
			if err != nil {
				errs[worker] = fmt.Errorf("initialize schema: %w", err)

				return
			}

			for i := worker; i < len(results); i += workers {
				results[i], errs[worker] = checkPage(set, input, input.Now.Pages[i], schema)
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
	return kblint.Finding{Rule: rule.Name, Level: rule.LevelOn(page), Problem: p, Fingerprint: ""}
}

func checkPage(
	set *kblint.Set,
	input Input,
	page *kb.Page,
	schema Schema,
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
			return nil, fmt.Errorf("%w: page.unreadable", ErrRule)
		}

		//nolint:exhaustruct_v5 // An unreadable page has no parsed location.
		emit(rule)(kblint.Problem{Message: page.Unreadable})

		return findings, nil
	}

	for _, failure := range schema.Check(page) {
		rule, ok := set.Get(failure.Rule)
		if !ok || rule.Scope() != kblint.SchemaScope {
			return nil, fmt.Errorf("%w: %q", ErrRule, failure.Rule)
		}

		if rule.AppliesTo(page.Type()) {
			emit(rule)(failure.Problem)
		}
	}

	pageRules(set, input, page, emit)

	return findings, nil
}

func pageRules(set *kblint.Set, input Input, page *kb.Page, emit func(kblint.Rule) kblint.Emit) {
	for _, rule := range set.All() {
		if !rule.AppliesTo(page.Type()) {
			continue
		}

		switch check := rule.Check.(type) {
		case kblint.PageCheck:
			check(page, emit(rule))
		case kblint.CorpusCheck:
			check(page, input.Now, emit(rule))
		case kblint.FilesCheck:
			check(page, input.Files, emit(rule))
		case kblint.SchemaCheck, kblint.BaseCheck:
			// Evaluated separately.
		}
	}
}
