// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package kblint defines the knowledge base's rule contract.
package kblint

import (
	"cmp"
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
)

// Rule describes a check and how to act on its findings.
type Rule struct {
	Name              Name
	Level             Level
	Missing           bool
	Gone              bool // The rule finds code that left the file or repository.
	Summary, Why, Fix string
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
)

func (SchemaCheck) scope() Scope { return SchemaScope }
func (PageCheck) scope() Scope   { return "page" }
func (CorpusCheck) scope() Scope { return "corpus" }

// Scope returns the kind of check.
func (r Rule) Scope() Scope { return r.Check.scope() }

// LevelOn makes advice of what an unfinished page misses, and of code that's gone
// from under an unfinished or retired one.
func (r Rule) LevelOn(p *kb.Page) Level {
	if (r.Missing || r.Gone) && p.Status() == kb.WIP || r.Gone && p.Retired() {
		return Advice
	}

	return r.Level
}

// Set keeps rules in name order.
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

		if _, exists := set.byName[rule.Name]; exists {
			return nil, fmt.Errorf("%w: duplicate name %q", ErrInvalidRule, rule.Name)
		}

		set.byName[rule.Name] = rule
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

// Get resolves a rule by name.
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

	Rule  Name
	Level Level
}

// Report summarizes one evaluation.
type Report struct {
	Findings []Finding
	Pages    int
}

// Sort orders findings by page, position, rule, and evidence.
func Sort(findings []Finding) {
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
}
