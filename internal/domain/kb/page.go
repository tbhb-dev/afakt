// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package kb represents knowledge base pages and their indexes.
package kb

import (
	"slices"
	"strings"
)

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
type Link struct {
	Target string
	At     Span
}

// Kind identifies the metadata key that holds a page status.
type Kind struct{ StatusKey string }

// Page stores parsed metadata and Markdown elements.
type Page struct {
	Path       string
	Source     []byte
	Data       map[string]any
	Fields     map[string]Span
	Headings   []Heading
	Links      []Link
	Unreadable string
	Kind       Kind
}

// Text returns a string-valued metadata field.
func (p *Page) Text(key string) string {
	s, _ := p.Data[key].(string)

	return s
}

// Type returns the declared page type.
func (p *Page) Type() string { return p.Text("type") }

// ID returns the page identifier.
func (p *Page) ID() string { return p.Text("x-afakt-id") }

// Status returns the state for the declared type.
func (p *Page) Status() string { return p.Text(p.Kind.StatusKey) }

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

// Corpus indexes pages from a single snapshot.
type Corpus struct {
	Pages  []*Page
	byPath map[string]*Page
	byID   map[string][]*Page
}

// NewCorpus sorts pages by path and indexes their metadata.
func NewCorpus(pages []*Page, kinds map[string]Kind) *Corpus {
	slices.SortFunc(pages, func(a, b *Page) int { return strings.Compare(a.Path, b.Path) })

	corpus := &Corpus{Pages: pages, byPath: make(map[string]*Page), byID: make(map[string][]*Page)}
	for _, p := range pages {
		p.Kind = kinds[p.Type()]

		corpus.byPath[p.Path] = p
		if id := p.ID(); id != "" {
			corpus.byID[id] = append(corpus.byID[id], p)
		}
	}

	return corpus
}

// At looks up a page by path.
func (c *Corpus) At(name string) *Page { return c.byPath[name] }

// WithID returns every page declaring an identifier.
func (c *Corpus) WithID(id string) []*Page { return c.byID[id] }
