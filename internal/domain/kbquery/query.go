// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package kbquery finds knowledge base files by their fields.
package kbquery

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"

	"go.tbhb.dev/afakt/internal/domain/kb"
)

var errRelationName = errors.New("the schemas declare a relation with the name of a filter")

// Input holds the files to search and the filters they have to match.
type Input struct {
	Corpus    *kb.Corpus // Without it, Run checks only what the content of files can't change.
	Filters   []string   // Each is NAME:VALUE.
	Relations []string   // The names that the schemas declare, each once.
	// Path turns an argument into a repository path.
	Path      func(argument string) (string, error)
	HasFolder func(path string) bool
	Texts     map[string][]kb.Piece // By type. A text stands in for a missing title or description.
}

// Result describes a file that matches every filter.
type Result struct {
	ID          string    `json:"id"`
	Path        string    `json:"path"`
	Type        string    `json:"type"`
	Status      string    `json:"status"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	Lines       []kb.Line `json:"lines,omitempty"`
}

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
		quiet bool // Unmatched never names it.
		parse func(value string) (matcher, error)
	}
	filter struct {
		text    string
		quiet   bool
		matches matcher
	}
)

// kinds lists the filters by name. Each relation that the schemas declare or a
// file uses is one. A file's relation can't replace a fixed filter, and a declared
// one with such a name is a mistake in the schemas.
func (input Input) kinds() (map[string]kind, error) {
	known := map[string]kind{
		"id":     {once: true, quiet: false, parse: equals((*kb.Page).ID)},
		"type":   {once: true, quiet: false, parse: equals((*kb.Page).Type)},
		"status": {once: true, quiet: false, parse: equals((*kb.Page).Status)},
		"tag": {once: false, quiet: false, parse: func(value string) (matcher, error) {
			return func(page *kb.Page) bool { return slices.Contains(page.Tags(), value) }, nil
		}},
		"folder": {once: false, quiet: false, parse: input.folder},
		"code":   {once: false, quiet: false, parse: input.code},
		// Without a match, every file has the key, and that's no typing mistake.
		"without": {once: false, quiet: true, parse: input.without},
	}

	for _, name := range input.Relations {
		if _, ok := known[name]; ok {
			return nil, fmt.Errorf("%w: %s", errRelationName, name)
		}

		known[name] = kind{once: false, quiet: false, parse: input.relation(name)}
	}

	for _, page := range input.readable() {
		for name := range page.Relations() {
			if _, ok := known[name]; !ok {
				known[name] = kind{once: false, quiet: false, parse: input.relation(name)}
			}
		}
	}

	return known, nil
}

// readable lists the files that filters can match, and none without a corpus.
func (input Input) readable() []*kb.Page {
	if input.Corpus == nil {
		return nil
	}

	return slices.DeleteFunc(slices.Clone(input.Corpus.Pages), func(page *kb.Page) bool {
		return page.Unreadable != ""
	})
}

func equals(field func(*kb.Page) string) func(string) (matcher, error) {
	return func(value string) (matcher, error) {
		return func(page *kb.Page) bool { return field(page) == value }, nil
	}
}

func (input Input) folder(value string) (matcher, error) {
	folder, err := input.Path(value)
	if err != nil {
		return nil, usage("folder: %v", err)
	}

	if !input.HasFolder(folder) {
		return nil, usage("folder: no folder has the path %s", folder)
	}

	return func(page *kb.Page) bool {
		return folder == "." || strings.HasPrefix(page.Path, folder+"/")
	}, nil
}

// code matches the files that name the code at a path, which needn't exist yet.
func (input Input) code(value string) (matcher, error) {
	name, err := input.Path(value)
	if err != nil {
		return nil, usage("code: %v", err)
	}

	return func(page *kb.Page) bool { return page.CodeKey(name) != "" }, nil
}

func (input Input) without(key string) (matcher, error) {
	known := input.Corpus == nil
	for _, page := range input.readable() {
		_, has := page.Data[key]
		known = known || has
	}

	if !known {
		return nil, usage("no file has the key %q", key)
	}

	return func(page *kb.Page) bool {
		switch value := page.Data[key].(type) {
		case nil:
			return true
		case string:
			return value == ""
		case []any:
			return len(value) == 0
		case map[string]any:
			return len(value) == 0
		default:
			return false
		}
	}, nil
}

func (input Input) relation(name string) func(string) (matcher, error) {
	return func(value string) (matcher, error) {
		targets, err := input.targets(name, value)
		if err != nil {
			return nil, err
		}

		return func(page *kb.Page) bool {
			return slices.ContainsFunc(page.Relations()[name], func(target string) bool {
				return slices.Contains(targets, target)
			})
		}, nil
	}
}

// targets finds what a relation's value names: a web address, every file with
// this ID, a file, or the index.md of a folder.
func (input Input) targets(name, value string) ([]string, error) {
	if strings.HasPrefix(value, "https://") {
		return []string{value}, nil
	}

	readable := kb.Corpus{Pages: input.readable(), SitePages: nil, Files: nil}
	if pages := readable.WithID(value); len(pages) > 0 {
		targets := make([]string, 0, len(pages))
		for _, page := range pages {
			targets = append(targets, page.Path)
		}

		return targets, nil
	}

	resolved, err := input.Path(value)
	if err != nil {
		return nil, usage("%s: %v", name, err)
	}

	for _, target := range []string{resolved, path.Join(resolved, "index.md")} {
		if readable.At(target) != nil {
			return []string{target}, nil
		}
	}

	return nil, usage("%s: no readable page or record has the ID %q or the path %s",
		name, value, resolved)
}

// Run finds the readable files that match every filter.
// A filter that can't be used is a *UsageError.
func Run(input Input) (Answer, error) {
	var answer Answer

	known, err := input.kinds()
	if err != nil {
		return answer, err
	}

	filters, err := input.parse(known)
	if err != nil || input.Corpus == nil {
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

func (input Input) parse(known map[string]kind) ([]filter, error) {
	seen := make(map[string]bool)
	filters := make([]filter, 0, len(input.Filters))

	for _, text := range input.Filters {
		name, value, _ := strings.Cut(text, ":")
		if name == "" || value == "" {
			return nil, usage("%q isn't a filter. Write NAME:VALUE, such as tag:docs", text)
		}

		kind, ok := known[name]
		if !ok && input.Corpus == nil {
			continue // Perhaps a file uses a relation with this name.
		}

		if !ok {
			names := strings.Join(slices.Sorted(maps.Keys(known)), ", ")

			return nil, usage("unknown filter %q. Filters: %s", name, names)
		}

		if kind.once && seen[name] {
			return nil, usage("%s can be given only once, because a file has one", name)
		}

		seen[name] = true

		matches, err := kind.parse(value)
		if err != nil {
			return nil, err
		}

		filters = append(filters, filter{text: text, quiet: kind.quiet, matches: matches})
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
		if !filter.quiet && !found[i] && !slices.Contains(texts, filter.text) {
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
		Status:      page.Status(),
		Title:       cmp.Or(page.Title(), text, page.Path),
		Description: description,
		Lines:       page.Lines(),
	}
}
