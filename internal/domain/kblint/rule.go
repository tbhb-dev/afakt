// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package kblint defines the knowledge base's rule contract.
package kblint

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"reflect"
	"regexp"
	"slices"

	"go.tbhb.dev/afakt/internal/domain/kb"
)

type (
	// Name identifies a rule across runs.
	Name string
	// Level determines whether a finding blocks.
	Level string
	// Scope identifies the inputs a check uses.
	Scope string
)

// Levels and check scopes.
const (
	Error       Level = "error"
	Advice      Level = "advice"
	SchemaScope Scope = "schema"
	BaseScope   Scope = "base"
)

// Rule describes a check and how to act on its findings.
type Rule struct {
	Name              Name
	Level             Level
	Missing           bool
	Types             []string
	Summary, Why, Fix string
	Replaces          []Name
	Check             Check
}

// Check restricts rules to one of the supported input scopes.
type Check interface{ scope() Scope }

type (
	// SchemaCheck delegates to the schema adapter.
	SchemaCheck struct{}
	// PageCheck inspects one page.
	PageCheck func(*kb.Page, Emit)
	// CorpusCheck inspects a page in relation to its peers.
	CorpusCheck func(*kb.Page, *kb.Corpus, Emit)
	// FilesCheck inspects a page against repository paths.
	FilesCheck func(*kb.Page, kb.Files, Emit)
	// BaseCheck compares repository views.
	BaseCheck func(now, base *kb.Corpus, emit Emit)
)

func (SchemaCheck) scope() Scope { return SchemaScope }
func (PageCheck) scope() Scope   { return "page" }
func (CorpusCheck) scope() Scope { return "corpus" }
func (FilesCheck) scope() Scope  { return "files" }
func (BaseCheck) scope() Scope   { return BaseScope }

// Scope returns the kind of check.
func (r Rule) Scope() Scope { return r.Check.scope() }

// AppliesTo reports whether the rule includes the given page type.
func (r Rule) AppliesTo(pageType string) bool {
	return len(r.Types) == 0 || slices.Contains(r.Types, pageType)
}

// LevelOn accounts for unfinished pages when the rule detects missing content.
func (r Rule) LevelOn(p *kb.Page) Level {
	if r.Missing && p != nil && p.Status() == kb.WIP {
		return Advice
	}

	return r.Level
}

// Set keeps rules in name order and resolves their previous names.
type Set struct {
	rules  []Rule
	byName map[Name]Rule
}

// ErrInvalidRule signals an invalid rule descriptor.
var ErrInvalidRule = errors.New("invalid rule")

var ruleName = regexp.MustCompile(`^[a-z]+(-[a-z]+)*(\.[a-z]+(-[a-z]+)*)+$`)

// NewSet validates and orders the supplied rule descriptions.
func NewSet(rules ...Rule) (*Set, error) {
	set := &Set{byName: make(map[Name]Rule), rules: slices.Clone(rules)}
	slices.SortFunc(set.rules, func(a, b Rule) int { return cmp.Compare(a.Name, b.Name) })

	for _, rule := range set.rules {
		if !validRule(rule) {
			return nil, fmt.Errorf(
				"%w: %q needs a valid name, level, check and guidance",
				ErrInvalidRule,
				rule.Name,
			)
		}

		for _, name := range append([]Name{rule.Name}, rule.Replaces...) {
			if !ruleName.MatchString(string(name)) {
				return nil, fmt.Errorf("%w: invalid name %q", ErrInvalidRule, name)
			}

			if _, exists := set.byName[name]; exists {
				return nil, fmt.Errorf("%w: duplicate name %q", ErrInvalidRule, name)
			}

			set.byName[name] = rule
		}
	}

	return set, nil
}

func validCheck(check Check) bool {
	value := reflect.ValueOf(check)
	_, schema := check.(SchemaCheck)

	return schema || (value.Kind() == reflect.Func && !value.IsNil())
}

func validRule(rule Rule) bool {
	return ruleName.MatchString(string(rule.Name)) && validCheck(rule.Check) &&
		(rule.Level == Error || rule.Level == Advice) && rule.Summary != "" && rule.Why != "" && rule.Fix != ""
}

// All returns the rules in name order.
func (s *Set) All() []Rule { return slices.Clone(s.rules) }

// Get resolves a current or replaced name.
func (s *Set) Get(name Name) (Rule, bool) {
	rule, ok := s.byName[name]

	return rule, ok
}

// Problem contains the evidence supplied by a check.
type Problem struct {
	Page              string
	At                kb.Span
	Key, Message, Got string
	Allowed           []string
	Related           []Related
}

// Failure associates schema evidence with its declared rule.
type Failure struct {
	Problem

	Rule Name
}

// Related points to another location relevant to a problem.
type Related struct {
	Page string
	At   kb.Span
	Note string
}

// Emit records evidence produced by a check.
type Emit func(Problem)

// Finding attaches a rule and severity to evidence.
type Finding struct {
	Problem

	Rule        Name
	Level       Level
	Fingerprint string
}

// Report summarizes one evaluation.
type Report struct {
	Findings []Finding
	Pages    int
	Skipped  []Scope
}

// Stamp orders findings and identifies repeated instances of the same problem.
func Stamp(findings []Finding, corpus *kb.Corpus) {
	slices.SortStableFunc(findings, func(left, right Finding) int {
		return cmp.Or(
			cmp.Compare(left.Page, right.Page),
			cmp.Compare(left.At.Start, right.At.Start),
			cmp.Compare(left.Rule, right.Rule),
			cmp.Compare(left.Key, right.Key),
			cmp.Compare(left.Got, right.Got),
			cmp.Compare(left.At.End, right.At.End),
			cmp.Compare(left.Message, right.Message),
		)
	})

	seen := make(map[string]int)

	for i := range findings {
		finding := &findings[i]

		identity := "path:" + finding.Page

		page := corpus.At(finding.Page)
		if page != nil && page.ID() != "" && len(corpus.WithID(page.ID())) == 1 {
			identity = "id:" + page.ID()
		}

		key := fmt.Sprintf("%q/%q/%q/%q", finding.Rule, identity, finding.Key, finding.Got)
		seen[key]++
		digest := sha256.Sum256(fmt.Appendf(nil, "%s/%d", key, seen[key]))
		finding.Fingerprint = hex.EncodeToString(digest[:16])
	}
}
