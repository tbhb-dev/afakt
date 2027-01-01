// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"go.tbhb.dev/afakt/internal/modules/knowledge/internal/domain"
	"go.tbhb.dev/afakt/internal/modules/knowledge/internal/domain/lint"
)

// Load checks the files on disk. Selected pages may be absolute or relative to
// dir, and then the report covers only them. With changed, it covers all pages,
// but only the changed ones are checked against the schemas.
func (r *Reader) Load(
	ctx context.Context, dir, tree string, pages []string, changed func(page string) bool,
) (lint.Report, *domain.Corpus, error) {
	var none lint.Report

	root, err := r.sources.Root(ctx, dir, tree)
	if err != nil {
		return none, nil, fmt.Errorf("load repository: %w", err)
	}

	pages, err = r.sources.Relative(ctx, domain.Paths{
		Root: root, Dir: dir, Names: pages, ResolveLinks: true,
	})
	if err != nil {
		return none, nil, errors.Join(err)
	}

	view, err := r.openDisk(ctx, root, tree)
	if err != nil {
		return none, nil, err
	}

	// A schema finding is always about its own page, so no other page needs one.
	if changed == nil {
		changed = func(page string) bool { return len(pages) == 0 || slices.Contains(pages, page) }
	}

	now, err := r.load(ctx, view, "", changed)
	if err != nil {
		return none, nil, err
	}

	err = readNamed(ctx, view, now.corpus)
	if err != nil {
		return none, nil, err
	}

	for _, name := range pages {
		if now.corpus.At(name) == nil {
			return none, nil, fmt.Errorf("%w: %q", errMissingPage, name)
		}
	}

	findings, err := now.check()
	if err != nil {
		return none, nil, err
	}

	lint.Sort(findings)

	report := lint.Report{
		Pages: len(now.corpus.Pages),
		Findings: slices.DeleteFunc(findings, func(f lint.Finding) bool {
			return !touches(f, pages)
		}),
	}

	// Parsing and checking take no context, so report an interruption during them here.
	return report, now.corpus, errors.Join(ctx.Err())
}

// noSchema is for commands that don't check pages.
func noSchema(string) bool { return false }

func touches(f lint.Finding, pages []string) bool {
	return len(pages) == 0 || slices.Contains(pages, f.Page) ||
		slices.ContainsFunc(f.Related, func(r lint.Related) bool {
			return slices.Contains(pages, r.Page)
		})
}

// errRule means that an adapter reports a rule that nobody declared.
var errRule = errors.New("unknown rule")

// check applies all rules but those of the schemas, and adds what the schemas found.
func (l loaded) check() ([]lint.Finding, error) {
	var findings []lint.Finding

	for i, page := range l.corpus.Pages {
		failures := l.failures[i]

		if page.Unreadable == "" {
			findings = append(findings, l.evaluate(page)...)
		} else {
			failures = make([]lint.Failure, 1) // Such a page has no parsed location.
			failures[0].Rule, failures[0].Message = "page.unreadable", page.Unreadable
		}

		for _, failure := range failures {
			rule, ok := l.rules.Get(failure.Rule)
			if !ok {
				return nil, fmt.Errorf("%w: %q", errRule, failure.Rule)
			}

			findings = append(findings, finding(rule, page, failure.Problem))
		}
	}

	return findings, nil
}

func (l loaded) evaluate(page *domain.Page) []lint.Finding {
	var findings []lint.Finding

	for _, rule := range l.rules.All() {
		emit := func(p lint.Problem) { findings = append(findings, finding(rule, page, p)) }

		switch evaluate := rule.Check.(type) {
		case lint.PageCheck:
			evaluate(page, emit)
		case lint.CorpusCheck:
			evaluate(page, l.corpus, emit)
		case lint.SchemaCheck:
			// The schema reports these.
		}
	}

	return findings
}

func finding(rule lint.Rule, page *domain.Page, p lint.Problem) lint.Finding {
	p.Page = page.Path

	return lint.Finding{Rule: rule.Name, Level: rule.LevelOn(page), Problem: p}
}
