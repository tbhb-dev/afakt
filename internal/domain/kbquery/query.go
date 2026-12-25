// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package kbquery finds knowledge base files by their fields.
package kbquery

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strings"

	"go.tbhb.dev/afakt/internal/domain/kb"
)

// Input holds the files to search and the filters they have to match.
type Input struct {
	Corpus  *kb.Corpus
	Filters []string              // Each is NAME:VALUE.
	Texts   map[string][]kb.Piece // By type. A text stands in for a missing title or description.
}

// Result describes a file that matches every filter.
type Result struct{ ID, Path, Type, Title, Description string }

// Answer lists the matching files and what the search couldn't cover.
type Answer struct {
	Results    []Result // In the order of their paths.
	Read       int      // Without the unreadable files.
	Unreadable []string // Paths of files that no filter can match.
	Unmatched  []string // If there are no results: the filters that match no file even alone, each once.
}

// UsageError reports a filter that can't be used.
type UsageError struct{ Message string }

func (e *UsageError) Error() string { return e.Message }

type (
	matcher func(*kb.Page) bool
	// kind describes the filters that share a name.
	kind struct {
		once  bool // A file has only one such value.
		parse func(value string) matcher
	}
	filter struct {
		text    string
		matches matcher
	}
)

func kinds() map[string]kind {
	return map[string]kind{
		"id":   {once: true, parse: equals((*kb.Page).ID)},
		"type": {once: true, parse: equals((*kb.Page).Type)},
		"tag": {once: false, parse: func(value string) matcher {
			return func(page *kb.Page) bool { return slices.Contains(page.Tags(), value) }
		}},
	}
}

func equals(field func(*kb.Page) string) func(string) matcher {
	return func(value string) matcher {
		return func(page *kb.Page) bool { return field(page) == value }
	}
}

// Run finds the readable files that match every filter.
// A filter that can't be used is a *UsageError.
func Run(input Input) (Answer, error) {
	var answer Answer

	filters, err := parse(input.Filters)
	if err != nil {
		return answer, err
	}

	pages := slices.SortedFunc(slices.Values(input.Corpus.Pages), func(a, b *kb.Page) int {
		return cmp.Compare(a.Path, b.Path)
	})
	found := make([]bool, len(filters)) // Whether each filter matches any file.

	for _, page := range pages {
		if page.Unreadable != "" {
			answer.Unreadable = append(answer.Unreadable, page.Path)

			continue
		}

		answer.Read++

		if matchesAll(page, filters, found) {
			answer.Results = append(answer.Results, result(page, input.Texts[page.Type()]))
		}
	}

	if len(answer.Results) == 0 {
		answer.Unmatched = unmatched(filters, found)
	}

	return answer, nil
}

func parse(texts []string) ([]filter, error) {
	known := kinds()
	seen := make(map[string]bool)
	filters := make([]filter, 0, len(texts))

	for _, text := range texts {
		name, value, _ := strings.Cut(text, ":")
		if name == "" || value == "" {
			return nil, usage("%q isn't a filter. Write NAME:VALUE, such as tag:docs", text)
		}

		kind, ok := known[name]
		if !ok {
			names := strings.Join(slices.Sorted(maps.Keys(known)), ", ")

			return nil, usage("unknown filter %q. Filters: %s", name, names)
		}

		if kind.once && seen[name] {
			return nil, usage("%s can be given only once, because a file has one", name)
		}

		seen[name] = true

		filters = append(filters, filter{text: text, matches: kind.parse(value)})
	}

	return filters, nil
}

func usage(format string, args ...any) error {
	return &UsageError{Message: fmt.Sprintf(format, args...)}
}

// matchesAll tries every filter, even after one fails, to record in found which ones match.
func matchesAll(page *kb.Page, filters []filter, found []bool) bool {
	all := true

	for i, filter := range filters {
		if filter.matches(page) {
			found[i] = true
		} else {
			all = false
		}
	}

	return all
}

func unmatched(filters []filter, found []bool) []string {
	var texts []string

	for i, filter := range filters {
		if !found[i] && !slices.Contains(texts, filter.text) {
			texts = append(texts, filter.text)
		}
	}

	return texts
}

func result(page *kb.Page, pieces []kb.Piece) Result {
	text := page.Text(pieces)

	description := page.Description()
	if page.Title() != "" {
		description = cmp.Or(description, text)
	}

	return Result{
		ID:          page.ID(),
		Path:        page.Path,
		Type:        page.Type(),
		Title:       cmp.Or(page.Title(), text, page.Path),
		Description: description,
	}
}
