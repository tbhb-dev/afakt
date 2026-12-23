// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package kb represents knowledge base pages.
package kb

import "strings"

// Span identifies a half-open byte interval in the original document.
type Span struct{ Start, End int }

// Heading records the visible title and location of a Markdown heading.
type Heading struct {
	Level int
	Title string
	At    Span
}

// Link records a destination and its location in the document.
// For reference links, At locates the reference at its use.
// For an empty inline destination, At is an empty span at the start of the link or image.
type Link struct {
	Target string // Raw destination spelling, including Markdown escapes.
	At     Span
}

// Page stores parsed metadata and Markdown elements.
type Page struct {
	Path       string
	Source     []byte
	Data       map[string]any
	Fields     map[string]Span
	Headings   []Heading
	Links      []Link
	Unreadable string
}

// Place returns the nearest recorded value containing the requested key.
func (p *Page) Place(key string) Span {
	if span, ok := p.Fields[key]; ok {
		return span
	}

	if i := strings.LastIndexAny(key, ".["); i >= 0 {
		return p.Place(key[:i])
	}

	return Span{Start: 0, End: 0}
}
