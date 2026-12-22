// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package kb represents knowledge base pages and their indexes.
package kb

import (
	"path"
	"slices"
	"strings"
)

// Span identifies a half-open byte interval in the original document.
type Span struct{ Start, End int }

type Heading struct {
	Level int
	Title string
	At    Span
}

type Link struct {
	Target string
	At     Span
}

type Kind struct {
	StatusKey string
}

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

func (p *Page) Text(key string) string {
	s, _ := p.Data[key].(string)
	return s
}

func (p *Page) Type() string   { return p.Text("type") }
func (p *Page) ID() string     { return p.Text("x-afakt-id") }
func (p *Page) Status() string { return p.Text(p.Kind.StatusKey) }

// Place returns the nearest recorded value containing the requested key.
func (p *Page) Place(key string) Span {
	for key != "" {
		if span, ok := p.Fields[key]; ok {
			return span
		}
		i := strings.LastIndexAny(key, ".[")
		if i < 0 {
			break
		}
		key = key[:i]
	}
	return Span{}
}

func (p *Page) Resolve(target string) string { return path.Join(path.Dir(p.Path), target) }

type Corpus struct {
	Pages  []*Page
	byPath map[string]*Page
	byID   map[string][]*Page
}

func NewCorpus(pages []*Page, kinds map[string]Kind) *Corpus {
	slices.SortFunc(pages, func(a, b *Page) int { return strings.Compare(a.Path, b.Path) })
	c := &Corpus{Pages: pages, byPath: make(map[string]*Page), byID: make(map[string][]*Page)}
	for _, p := range pages {
		p.Kind = kinds[p.Type()]
		c.byPath[p.Path] = p
		if id := p.ID(); id != "" {
			c.byID[id] = append(c.byID[id], p)
		}
	}
	return c
}

func (c *Corpus) At(name string) *Page     { return c.byPath[name] }
func (c *Corpus) WithID(id string) []*Page { return c.byID[id] }
