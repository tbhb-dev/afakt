// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package kb represents knowledge base pages.
package kb

import (
	"encoding/json"
	"path"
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

// Outline records document-level blocks before and under Markdown headings.
type Outline struct {
	Preamble []string
	Headings []OutlineHeading
}

// OutlineHeading records a heading and the blocks before the next heading.
type OutlineHeading struct {
	Heading

	Blocks []string
}

// Link records a destination and its location in the document.
// For reference links, At locates the reference at its use.
// For an empty inline destination, At is an empty span at the start of the link or image.
type Link struct {
	Target string // Raw destination spelling, including Markdown escapes.
	At     Span
}

// Citation records a rule ID and its source location. Key is set for YAML fields.
// InCode marks IDs read from inline code that is not a rule link's matching label.
type Citation struct {
	ID     string
	At     Span
	Key    string
	InCode bool
}

// Kind describes the schema metadata for a page type.
type Kind struct{ StatusKey string }

// Page stores parsed metadata and Markdown elements.
type Page struct {
	Kind       Kind
	Path       string
	Source     []byte
	Body       []byte // The Markdown after the front matter. A record has none.
	Data       map[string]any
	Fields     map[string]Span
	Outline    Outline
	Links      []Link
	Citations  []Citation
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

// WIP marks pages whose content is unfinished.
const WIP = "wip"

// Corpus holds the pages in one view of the knowledge base.
type Corpus struct {
	Pages     []*Page
	SitePages []string // Astro page paths relative to docs/src/pages.
	Files     []string // The files that the reader listed, in order.
	named     map[string][]byte
}

// HasFile reports whether the view has the file or, for a name that ends in a
// slash, a file below that folder.
func (c *Corpus) HasFile(name string) bool {
	index, found := slices.BinarySearch(c.Files, name)
	if !strings.HasSuffix(name, "/") {
		return found
	}

	return index < len(c.Files) && strings.HasPrefix(c.Files[index], name)
}

// Paths returns the entries under x-afakt-paths. A folder ends in a slash.
func (p *Page) Paths() []string {
	values, _ := p.Data["x-afakt-paths"].([]any)

	return stringsIn(values)
}

// CodeFiles returns the files under x-afakt-code.
func (p *Page) CodeFiles() []string {
	entries, _ := p.Data["x-afakt-code"].([]any)

	files := make([]any, 0, len(entries))
	for _, entry := range entries {
		fields, _ := entry.(map[string]any)
		files = append(files, fields["file"])
	}

	return stringsIn(files)
}

// CodeKey returns the key under which the page names the file or folder at name, and
// the entry itself. Both are empty if there's none. A folder under x-afakt-paths covers
// everything below it, and a folder at name finds every entry below that one.
func (p *Page) CodeKey(name string) (string, string) {
	asked := strings.TrimPrefix(path.Clean(name)+"/", "./")
	named := func(entry string) bool {
		folder := strings.TrimSuffix(entry, "/") + "/"

		return strings.HasPrefix(folder, asked) ||
			folder == entry && strings.HasPrefix(asked, folder)
	}

	for _, entry := range p.Paths() {
		if named(entry) {
			return "x-afakt-paths", entry
		}
	}

	for _, entry := range p.CodeFiles() {
		if named(entry) {
			return "x-afakt-code", entry
		}
	}

	return "", ""
}

// ID reads the declared page identifier.
func (p *Page) ID() string { return p.field("x-afakt-id") }

// Type reads the declared page classification.
func (p *Page) Type() string { return p.field("type") }

// Title reads the declared title.
func (p *Page) Title() string { return p.field("title") }

// Description reads the declared summary.
func (p *Page) Description() string { return p.field("description") }

// Tags reads the declared tags and skips values that aren't strings.
func (p *Page) Tags() []string {
	values, _ := p.Data["tags"].([]any)

	return stringsIn(values)
}

func stringsIn(values []any) []string {
	var texts []string

	for _, value := range values {
		if text, ok := value.(string); ok {
			texts = append(texts, text)
		}
	}

	return texts
}

// Target resolves a relation's link to a repository path. A web address stays
// as it is, and a link of only dots means the index.md of that folder.
func (p *Page) Target(link string) string {
	if strings.HasPrefix(link, "https://") {
		return link
	}

	target := path.Join(path.Dir(p.Path), link)
	if strings.HasSuffix(link, ".") {
		target = path.Join(target, "index.md")
	}

	return target
}

// Relations returns the resolved targets under x-afakt-relations by relation name.
func (p *Page) Relations() map[string][]string {
	targets := make(map[string][]string)

	relations, _ := p.Data["x-afakt-relations"].(map[string]any)
	for name, value := range relations {
		links, _ := value.([]any)
		for _, link := range stringsIn(links) {
			targets[name] = append(targets[name], p.Target(link))
		}
	}

	return targets
}

// Values lists what the page's fields have under key, which has a dot before each
// nested name. In a list, the rest of the key applies to each element. At the end of
// the key, a string is itself, and a number or a boolean is written as in JSON. A
// mapping and null have no text.
func (p *Page) Values(key string) []string {
	return valuesAt(p.Data, strings.Split(key, "."))
}

func valuesAt(value any, names []string) []string {
	if list, ok := value.([]any); ok {
		found := make([]string, 0, len(list))
		for _, element := range list {
			found = append(found, valuesAt(element, names)...)
		}

		return found
	}

	if len(names) > 0 {
		return valuesAt(below(value, names[0]), names[1:])
	}

	return scalar(value)
}

// below reads the value of name in a mapping, and nil in anything else.
func below(value any, name string) any {
	switch fields := value.(type) {
	case map[string]any:
		return fields[name]
	case map[any]any: // YAML gives this for a mapping with a key that isn't a string.
		return fields[name]
	default:
		return nil
	}
}

// scalar writes a string, a number or a boolean as the one text of a list.
func scalar(value any) []string {
	switch value := value.(type) {
	case string:
		return []string{value}
	case bool, int, int64, uint64, float64:
		data, err := json.Marshal(value)
		if err != nil {
			return []string{""} // JSON can't hold .nan or .inf, so no filter matches them.
		}

		return []string{string(data)}
	default:
		return nil
	}
}

// Status reads the declared review status.
func (p *Page) Status() string {
	if p.Kind.StatusKey == "" {
		return ""
	}

	return p.field(p.Kind.StatusKey)
}

func (p *Page) field(key string) string {
	value, _ := p.Data[key].(string)

	return value
}

// At finds a page by repository-relative path.
func (c *Corpus) At(path string) *Page {
	for _, p := range c.Pages {
		if p.Path == path {
			return p
		}
	}

	return nil
}

// WithID returns all pages declaring an ID, including duplicates.
func (c *Corpus) WithID(id string) []*Page {
	var pages []*Page

	for _, p := range c.Pages {
		if p.ID() == id {
			pages = append(pages, p)
		}
	}

	return pages
}
