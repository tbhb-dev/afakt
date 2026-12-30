// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package domain

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"
)

var errRelationName = errors.New("the schemas declare a relation with the name of a filter")

// Input holds the files to search.
type Input struct {
	Corpus    *Corpus
	Relations []string           // The names that the schemas declare, each once.
	Texts     map[string][]Piece // By type. A text stands in for a missing title or description.
}

// Query collects the filters that a file has to match.
type Query struct {
	input   Input
	known   map[string]kind
	seen    map[string]bool
	ruleID  string // The value of the id filter.
	filters []filter
}

// Filter is an argument whose name and form are right.
type Filter struct {
	Path string // The path that Add needs a Place for, as typed. Empty if it needs none.

	name, text, value string
	kind              kind
}

// Place says what the path of a filter means in the repository.
type Place struct {
	Path   string
	Folder bool  // A folder has this path.
	Err    error // Why the argument has no path in the repository.
}

// Result describes a file that matches every filter.
type Result struct {
	ID          string `json:"id"`
	Path        string `json:"path"`
	Type        string `json:"type"`
	Status      string `json:"status"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Rule        *Rule  `json:"rule,omitempty"` // The rule that the id filter found the file by.
}

// Rule is one rule of the file of a topic.
type Rule struct {
	ID    string `json:"id"`
	State string `json:"state"`           // "active" or "retired".
	Level string `json:"level,omitempty"` // Only an active rule has a level and a text.
	Text  string `json:"text,omitempty"`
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
	matcher func(*Page) bool
	// kind describes the filters that share a name.
	kind struct {
		once  bool                    // A file has only one such value.
		quiet bool                    // Unmatched never names it.
		place func(value string) bool // Whether the value is a path.
		parse func(value string, place Place) (matcher, error)
	}
	filter struct {
		text    string
		quiet   bool
		matches matcher
	}
)

// NewQuery returns a query without filters, which every readable file matches.
func NewQuery(input Input) (*Query, error) {
	known, err := input.kinds()
	if err != nil {
		return nil, err
	}

	return &Query{
		input: input, known: known, seen: make(map[string]bool), ruleID: "", filters: nil,
	}, nil
}

// kinds lists the filters by name. Each relation that the schemas declare or a
// file uses is one. A file's relation can't replace a fixed filter, and a declared
// one with such a name is a mistake in the schemas.
func (input Input) kinds() (map[string]kind, error) {
	known := map[string]kind{
		"id":      {once: true, quiet: false, place: never, parse: id},
		"type":    field((*Page).Type),
		"status":  field((*Page).Status),
		"tag":     {once: false, quiet: false, place: never, parse: tag},
		"folder":  {once: false, quiet: false, place: always, parse: folder},
		"code":    {once: false, quiet: false, place: always, parse: code},
		"without": {once: false, quiet: true, place: never, parse: input.without},
	}

	for _, name := range input.Relations {
		if _, ok := known[name]; ok {
			return nil, fmt.Errorf("%w: %s", errRelationName, name)
		}

		known[name] = input.relation(name)
	}

	for _, page := range input.readable() {
		for name := range page.Relations() {
			if _, ok := known[name]; !ok {
				known[name] = input.relation(name)
			}
		}
	}

	return known, nil
}

func always(string) bool { return true }

func never(string) bool { return false }

// readable lists the files that filters can match.
func (input Input) readable() []*Page {
	return slices.DeleteFunc(slices.Clone(input.Corpus.Pages), func(page *Page) bool {
		return page.Unreadable != ""
	})
}

func field(value func(*Page) string) kind {
	parse := func(want string, _ Place) (matcher, error) {
		return func(page *Page) bool { return value(page) == want }, nil
	}

	return kind{once: true, quiet: false, place: never, parse: parse}
}

// frontMatter matches the files with this value in the field at key, at any depth.
func (input Input) frontMatter(key string) kind {
	parse := func(want string, _ Place) (matcher, error) {
		known := slices.ContainsFunc(input.readable(), func(page *Page) bool {
			return len(page.Values(key)) > 0
		})
		if !known {
			return nil, usage("no file has a value to compare in the field %q", key)
		}

		return func(page *Page) bool { return slices.Contains(page.Values(key), want) }, nil
	}

	return kind{once: false, quiet: false, place: never, parse: parse}
}

// id matches a file by its own permanent ID, or by the ID of one of its rules.
func id(want string, _ Place) (matcher, error) {
	return func(page *Page) bool { return page.ID() == want || rule(page, want) != nil }, nil
}

func rule(page *Page, want string) *Rule {
	for _, found := range page.Rules() {
		if found.ID != want {
			continue
		}

		state := "active"
		if found.Retired {
			state = retiredStatus
		}

		return &Rule{ID: want, State: state, Level: found.Level, Text: found.Text}
	}

	return nil
}

func tag(value string, _ Place) (matcher, error) {
	return func(page *Page) bool { return slices.Contains(page.Tags(), value) }, nil
}

func folder(_ string, place Place) (matcher, error) {
	if place.Err != nil {
		return nil, usage("folder: %v", place.Err)
	}

	if !place.Folder {
		return nil, usage("folder: no folder has the path %s", place.Path)
	}

	return func(page *Page) bool {
		return place.Path == "." || strings.HasPrefix(page.Path, place.Path+"/")
	}, nil
}

// code matches the files that name the code at a path, which needn't exist yet.
func code(_ string, place Place) (matcher, error) {
	if place.Err != nil {
		return nil, usage("code: %v", place.Err)
	}

	return func(page *Page) bool {
		key, _ := page.CodeKey(place.Path)

		return key != ""
	}, nil
}

func (input Input) without(key string, _ Place) (matcher, error) {
	known := false

	for _, page := range input.readable() {
		_, has := page.Data[key]
		known = known || has
	}

	if !known {
		return nil, usage("no file has the key %q", key)
	}

	return func(page *Page) bool {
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

// relation matches the files with this relation to what its value names: a web
// address, every file with this ID, a file, or the index.md of a folder.
func (input Input) relation(name string) kind {
	readable := Corpus{Pages: input.readable(), SitePages: nil, Files: nil}
	place := func(value string) bool {
		return !strings.HasPrefix(value, "https://") && len(readable.WithID(value)) == 0
	}
	parse := func(value string, place Place) (matcher, error) {
		targets, err := targets(readable, name, value, place)
		if err != nil {
			return nil, err
		}

		return func(page *Page) bool {
			return slices.ContainsFunc(page.Relations()[name], func(target string) bool {
				return slices.Contains(targets, target)
			})
		}, nil
	}

	return kind{once: false, quiet: false, place: place, parse: parse}
}

func targets(readable Corpus, name, value string, place Place) ([]string, error) {
	if strings.HasPrefix(value, "https://") {
		return []string{value}, nil
	}

	if pages := readable.WithID(value); len(pages) > 0 {
		targets := make([]string, 0, len(pages))
		for _, page := range pages {
			targets = append(targets, page.Path)
		}

		return targets, nil
	}

	if place.Err != nil {
		return nil, usage("%s: %v", name, place.Err)
	}

	for _, target := range []string{place.Path, path.Join(place.Path, "index.md")} {
		if readable.At(target) != nil {
			return []string{target}, nil
		}
	}

	return nil, usage("%s: no readable page or record has the ID %q or the path %s",
		name, value, place.Path)
}

// Parse reads an argument of the form NAME:VALUE. One that can't be used is a
// *UsageError.
func (q *Query) Parse(text string) (Filter, error) {
	var none Filter

	name, value, _ := strings.Cut(text, ":")
	if name == "" || value == "" {
		return none, usage("%q isn't a filter. Write NAME:VALUE, such as tag:docs", text)
	}

	kind, known := q.known[name]
	// No relation has such a name, because the schemas allow no dot in one.
	if key, isField := strings.CutPrefix(name, "field."); isField {
		kind, known = q.input.frontMatter(key), true
	}

	if !known {
		names := strings.Join(slices.Sorted(maps.Keys(q.known)), ", ")

		return none, usage("unknown filter %q. Filters: %s", name, names)
	}

	if kind.once && q.seen[name] {
		return none, usage("%s can be given only once, because a file has one", name)
	}

	q.seen[name] = true

	filter := Filter{Path: "", name: name, text: text, value: value, kind: kind}
	if kind.place(value) {
		filter.Path = value
	}

	return filter, nil
}

// Add makes the query match only files that also match the filter. A place that
// the filter can't use is a *UsageError.
func (q *Query) Add(parsed Filter, place Place) error {
	matches, err := parsed.kind.parse(parsed.value, place)
	if err != nil {
		return err
	}

	if parsed.name == "id" {
		q.ruleID = parsed.value
	}

	q.filters = append(q.filters, filter{
		text: parsed.text, quiet: parsed.kind.quiet, matches: matches,
	})

	return nil
}

// Run finds the readable files that match every filter.
func (q *Query) Run() Answer {
	pages, answer, found := q.run()
	for _, page := range pages {
		item := result(page, q.input.Texts[page.Type()])
		item.Rule = rule(page, q.ruleID)
		answer.Results = append(answer.Results, item)
	}

	if len(pages) == 0 {
		// Without a match, every file has the key of a quiet filter, and that's no typing mistake.
		for i, filter := range q.filters {
			found[i] = found[i] || filter.quiet
		}

		answer.Unmatched = unmatched(q.filters, found)
	}

	return answer
}

// Export collects the files that match every filter, whole, in the order of their paths.
func (q *Query) Export(commit string) Export {
	selected, answer, found := q.run()
	pages := make([]ExportPage, 0, len(selected))

	for _, page := range selected {
		// maps.Collect gives no nil map, so missing front matter is {} in JSON.
		pages = append(pages, ExportPage{
			Result: result(page, q.input.Texts[page.Type()]), Body: string(page.Body),
			FrontMatter: maps.Collect(maps.All(page.Data)), Relations: page.Relations(),
		})
	}

	return Export{
		Commit: commit, Read: answer.Read, Total: len(pages), Pages: pages,
		Unmatched: unmatched(q.filters, found),
	}
}

// run selects the readable files that match every filter, in the order of their
// paths. The answer counts the files that it read, and has no results yet. The last
// result says whether each filter matches any file.
func (q *Query) run() ([]*Page, Answer, []bool) {
	var (
		selected []*Page
		answer   Answer
	)

	pages := slices.SortedFunc(slices.Values(q.input.Corpus.Pages), func(a, b *Page) int {
		return cmp.Compare(a.Path, b.Path)
	})
	found := make([]bool, len(q.filters))

	for _, page := range pages {
		if page.Unreadable != "" {
			answer.Unreadable = append(answer.Unreadable, page.Path)

			continue
		}

		answer.Read++

		if matchesAll(page, q.filters, found) {
			selected = append(selected, page)
		}
	}

	return selected, answer, found
}

func usage(format string, args ...any) error {
	return &UsageError{Message: fmt.Sprintf(format, args...)}
}

// matchesAll tries every filter, even after one fails, to record in found which ones match.
func matchesAll(page *Page, filters []filter, found []bool) bool {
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

func result(page *Page, pieces []Piece) Result {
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
		Rule:        nil,
	}
}
