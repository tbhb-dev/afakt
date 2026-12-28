// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//nolint:tagliatelle // An export's schema spells its field names in snake_case.
package kbquery

import (
	"errors"
	"fmt"
	"maps"
	"strings"
	"unicode/utf8"

	"go.tbhb.dev/afakt/internal/domain/kb"
)

// ErrUnreadable reports files that an export can't hold whole.
var ErrUnreadable = errors.New("unreadable files")

// Page is a whole page or record of an export.
type Page struct {
	Result

	FrontMatter map[string]any      `json:"front_matter"`
	Relations   map[string][]string `json:"relations"` // Repository paths and web addresses.
	Body        string              `json:"body"`      // As in the file. Empty for a record.
}

// Export has the whole files that match every filter.
type Export struct {
	Commit    string   `json:"commit"`
	Read      int      `json:"files_read"`
	Total     int      `json:"pages_total"`
	Pages     []Page   `json:"pages"`
	Unmatched []string `json:"-"` // Filters that match no file even alone, including without.
}

// CheckReadable names every file of a commit that an export can't hold.
func CheckReadable(commit string, corpus *kb.Corpus) error {
	var files []string

	for _, page := range corpus.Pages {
		reason := page.Unreadable
		if reason == "" && !utf8.Valid(page.Body) {
			reason = "The text isn't valid UTF-8."
		}

		if reason != "" {
			files = append(files, fmt.Sprintf("%s (%s)", page.Path, reason))
		}
	}

	if files == nil {
		return nil
	}

	return fmt.Errorf("commit %s has %w: %s", commit, ErrUnreadable, strings.Join(files, ", "))
}

// Export collects the files that match every filter, whole, in the order of their paths.
func (q *Query) Export(commit string) Export {
	selected, answer, found := q.run()
	pages := make([]Page, 0, len(selected))

	for _, page := range selected {
		// maps.Collect gives no nil map, so missing front matter is {} in JSON.
		// maps.Collect gives no nil map, so missing front matter is {} in JSON.
		pages = append(pages, Page{
			Result: result(page, q.input.Texts[page.Type()]), Body: string(page.Body),
			FrontMatter: maps.Collect(maps.All(page.Data)), Relations: page.Relations(),
		})
	}

	return Export{
		Commit: commit, Read: answer.Read, Total: len(pages), Pages: pages,
		Unmatched: unmatched(q.filters, found),
	}
}
