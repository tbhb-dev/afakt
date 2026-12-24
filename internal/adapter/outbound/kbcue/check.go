// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package kbcue

import (
	"fmt"
	"path"
	"regexp"
	"strings"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/errors"

	"go.tbhb.dev/afakt/internal/domain/kb"
	"go.tbhb.dev/afakt/internal/domain/kblint"
)

const typeKey = "type"

var statusKey = regexp.MustCompile(`^(status|x-afakt-.+-status)$`)

// evaluation keeps what the diagnostics of one page or record are derived from.
type evaluation struct {
	selected cue.Value // Doesn't exist when no schema covers the page.
	input    cue.Value
	errs     []errors.Error
}

// Check evaluates one page or record against its selected schema and only reads it.
// Each failure has CUE's own path and message, and doesn't name a rule yet.
func (s *Schema) Check(page *kb.Page) []kblint.Failure {
	result := s.evaluate(page)
	if !result.selected.Exists() {
		return []kblint.Failure{failure(page, typeKey, "No schema covers this type here.")}
	}

	failures := make([]kblint.Failure, 0, len(result.errs))

	for _, err := range result.errs {
		format, args := err.Msg()
		message := fmt.Sprintf(format, args...)
		failures = append(failures, failure(page, strings.Join(err.Path(), "."), message))
	}

	return failures
}

// Kind reads which top-level key holds the status of the page's type.
func (s *Schema) Kind(page *kb.Page) kb.Kind {
	fields := s.selected(page)
	if !fields.Exists() {
		return kb.Kind{StatusKey: ""}
	}

	if !isRecord(page) {
		fields = fields.LookupPath(cue.ParsePath("frontmatter"))
	}

	iter, err := fields.Fields(cue.Optional(true))
	for err == nil && iter.Next() {
		if key := iter.Selector().Unquoted(); statusKey.MatchString(key) {
			return kb.Kind{StatusKey: key}
		}
	}

	return kb.Kind{StatusKey: ""}
}

func (s *Schema) evaluate(page *kb.Page) evaluation {
	result := evaluation{selected: s.selected(page), input: s.input(page), errs: nil}
	if result.selected.Exists() {
		err := result.selected.Unify(result.input).Validate(cue.Concrete(true))
		result.errs = errors.Errors(err)
	}

	return result
}

// selected returns a value that doesn't exist when no schema covers the page.
func (s *Schema) selected(page *kb.Page) cue.Value {
	if isRecord(page) {
		relative, ok := strings.CutPrefix(page.Path, "docs/src/")
		if !ok {
			return cue.Value{}
		}

		folder, _, _ := strings.Cut(relative, "/")

		return s.records[folder]
	}

	if entry, ok := s.pages[page.Type()]; ok {
		return entry
	}

	if s.declared[page.Type()] {
		return s.generic
	}

	return cue.Value{}
}

func isRecord(page *kb.Page) bool { return path.Ext(page.Path) == ".yaml" }

func (s *Schema) input(page *kb.Page) cue.Value {
	var data any = page.Data

	if !isRecord(page) {
		headings := make([]any, 0, len(page.Outline.Headings))
		for _, heading := range page.Outline.Headings {
			headings = append(headings, map[string]any{
				"level": heading.Level, "title": heading.Title, "blocks": list(heading.Blocks),
			})
		}

		data = map[string]any{"frontmatter": page.Data, "outline": map[string]any{
			"preamble": list(page.Outline.Preamble), "headings": headings,
		}}
	}

	// By default, CUE reads a null as any value, which would satisfy a required key.
	return s.ctx.Encode(data, cue.NilIsAny(false))
}

// list keeps an empty list from becoming null.
func list(blocks []string) []string { return append([]string{}, blocks...) }

func failure(page *kb.Page, key, message string) kblint.Failure {
	//nolint:exhaustruct_v5 // The rule and the position come with the named findings.
	return kblint.Failure{Page: page.Path, Key: key, Message: message}
}
