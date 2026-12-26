// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package kbmarkdown reads YAML metadata and CommonMark with GFM and footnotes.
// In MDX, JSX attributes and comments are ignored when collecting links and headings.
package kbmarkdown

import (
	"bytes"
	"fmt"
	"path"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/yuin/goldmark/v2/ast"
	"github.com/yuin/goldmark/v2/extension"
	"github.com/yuin/goldmark/v2/parser"
	"github.com/yuin/goldmark/v2/text"
	"github.com/yuin/goldmark/v2/util"
	"go.yaml.in/yaml/v3"

	app "go.tbhb.dev/afakt/internal/app/kb"
	"go.tbhb.dev/afakt/internal/domain/kb"
)

const yamlExt = ".yaml"

// Parser reuses Goldmark parsers across sequential Parse calls.
// It is not safe for concurrent use.
type Parser struct {
	md  parser.Parser
	mdx parser.Parser
}

// Parsers makes a parser for each goroutine that needs one.
type Parsers struct{}

// NewParser returns a reusable Markdown and MDX parser.
//
//nolint:ireturn // The use case declares the parser that it calls.
func (Parsers) NewParser() app.Parser { return new(Parser) }

// Parse reads a page and records byte positions relative to src.
func (p *Parser) Parse(name string, src []byte) *kb.Page {
	page := new(kb.Page)
	page.Path, page.Source = name, src

	if path.Ext(name) == yamlExt {
		p.frontmatter(page, src, 0)

		return page
	}

	header, rest, _ := bytes.Cut(src, []byte("\n"))

	if string(bytes.TrimSuffix(header, []byte("\r"))) != "---" {
		page.Unreadable = "Frontmatter must begin on the first line."

		return page
	}

	start := len(src) - len(rest)
	end := start

	for line := range bytes.Lines(rest) {
		if string(bytes.TrimRight(line, "\r\n")) == "---" {
			if p.frontmatter(page, src[start:end], start) {
				p.markdown(page, end+len(line))
			}

			return page
		}

		end += len(line)
	}

	page.Unreadable = "Frontmatter has no closing delimiter."

	return page
}

// Parse reads a page and records byte positions relative to src.
func Parse(name string, src []byte) *kb.Page {
	return new(Parser).Parse(name, src)
}

func (p *Parser) frontmatter(page *kb.Page, src []byte, offset int) bool {
	if bytes.ContainsAny(src, "\u0085\u2028\u2029") ||
		bytes.Contains(bytes.ReplaceAll(src, []byte("\r\n"), nil), []byte("\r")) {
		page.Unreadable = "Frontmatter contains unsupported line breaks."

		return false
	}

	var doc yaml.Node

	err := yaml.Unmarshal(src, &doc)
	if err == nil && path.Ext(page.Path) == yamlExt &&
		(len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode) {
		page.Unreadable = "Record must be a YAML mapping."

		return false
	}

	if err == nil {
		keepTimes(&doc)

		err = doc.Decode(&page.Data)
	}

	if err != nil {
		page.Unreadable = fmt.Sprintf("Frontmatter contains invalid YAML: %v.", err)

		return false
	}

	page.Fields = make(map[string]kb.Span)
	if len(doc.Content) > 0 {
		scan := fields{
			source: src,
			offset: offset,
			page:   page,
			parser: p,
			line:   1,
			column: 1,
			cursor: 0,
		}
		scan.visit(doc.Content[0], "", true)
	}

	return true
}

// keepTimes makes YAML dates and times decode to the text in the source.
func keepTimes(node *yaml.Node) {
	if node.Kind == yaml.ScalarNode && node.ShortTag() == "!!timestamp" {
		node.Tag = "!!str"
	}

	for _, child := range node.Content {
		keepTimes(child)
	}
}

//nolint:ireturn // Goldmark exposes its parser as an interface.
func (p *Parser) markdownParser(mdx bool) parser.Parser {
	if mdx {
		if p.mdx == nil {
			extra := mdxOptions()
			options := make([]parser.Option, 1, 1+len(extra))
			options[0] = parser.WithExtensions(
				extension.NewGFMParser(),
				extension.NewFootnoteParser(),
			)
			p.mdx = parser.New(append(options, extra...)...)
		}

		return p.mdx
	}

	if p.md == nil {
		p.md = parser.New(
			parser.WithExtensions(extension.NewGFMParser(), extension.NewFootnoteParser()),
		)
	}

	return p.md
}

func (p *Parser) markdown(page *kb.Page, offset int) {
	root, body := p.parseMarkdown(page.Source[offset:], path.Ext(page.Path) == ".mdx")
	collectElements(page, root, body, offset)
}

//nolint:ireturn // Goldmark exposes the parsed document as a node.
func (p *Parser) parseMarkdown(body []byte, mdx bool) (ast.Node, []byte) {
	markdownParser := p.markdownParser(mdx)
	root := markdownParser.Parse(body)

	if mdx {
		masked := maskAttributes(body, root)
		if masked != nil {
			body = masked
			root = markdownParser.Parse(body)
		}
	}

	return root, body
}

func collectElements(page *kb.Page, root ast.Node, body []byte, offset int) {
	page.Outline = kb.Outline{Preamble: []string{}, Headings: []kb.OutlineHeading{}}
	blocks := &page.Outline.Preamble

	_ = ast.Walk(root, func(element ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}

		for citation := range nodeCitations(element, body, page.Path, false) {
			citation.At.Start += offset
			citation.At.End += offset
			page.Citations = append(page.Citations, citation)
		}

		switch node := element.(type) {
		case *ast.Heading:
			if element.Parent() == root {
				page.Outline.Headings = append(page.Outline.Headings, kb.OutlineHeading{
					Level:  node.Level,
					Title:  strings.TrimSpace(title(node, body)),
					At:     headingSpan(node, page.Source[offset:], offset),
					Blocks: []string{},
				})
				blocks = &page.Outline.Headings[len(page.Outline.Headings)-1].Blocks
			}
		case *ast.Link:
			addLink(page, node.Destination, node.Reference, offset, node.Pos())
		case *ast.Image:
			addLink(page, node.Destination, node.Reference, offset, node.Pos())
		case *ast.AutoLink:
			addLink(page, node.Label, nil, offset, node.Pos())
		default:
			if element.Parent() == root {
				*blocks = append(*blocks, blockName(element))
			}
		}

		return ast.WalkContinue, nil
	})
}

// blockName uses the block vocabulary of the documentation schema exporter.
func blockName(node ast.Node) string {
	switch node.(type) {
	case *ast.CodeBlock:
		return "code"
	case *ast.HTMLBlock:
		return "html"
	case *ast.LinkReferenceDefinition:
		return "definition"
	default:
		name := node.Kind().String()

		return strings.ToLower(name[:1]) + name[1:]
	}
}

// mdxOptions retains CommonMark's inline and paragraph parsers, omitting
// the HTML block parser, which consumes Markdown inside JSX.
//
//nolint:mnd // Preserve the priorities documented by CommonMark.
func mdxOptions() []parser.Option {
	common := parser.NewCommonMark().ParserOptions(new(parser.Config))
	common[0] = parser.WithBlockParsers(
		util.Prioritized(parser.NewSetextHeadingParser(), 100),
		util.Prioritized(parser.NewThematicBreakParser(), 200),
		util.Prioritized(parser.NewListParser(), 300),
		util.Prioritized(parser.NewListItemParser(), 400),
		util.Prioritized(parser.NewCodeBlockParser(), 500),
		util.Prioritized(parser.NewATXHeadingParser(), 600),
		util.Prioritized(parser.NewFencedCodeBlockParser(), 700),
		util.Prioritized(parser.NewBlockquoteParser(), 800),
		util.Prioritized(parser.NewParagraphParser(), 1000),
	)

	return append([]parser.Option{parser.WithDefaultParsers(false)}, common...)
}

func headingSpan(node *ast.Heading, body []byte, offset int) kb.Span {
	start := node.Pos()

	end := start
	if lines := node.Source(); len(lines) > 0 {
		end = len(bytes.TrimRight(body[:lines[len(lines)-1].Stop], "\r\n"))
	}

	line, rest, more := bytes.Cut(body[end:], []byte("\n"))
	end += len(line)

	if node.HeadingKind == ast.HeadingKindSetext && more {
		underline, _, _ := bytes.Cut(rest, []byte("\n"))
		end += 1 + len(underline)
	}

	end = max(start, len(bytes.TrimRight(body[:end], "\r\n")))

	return kb.Span{Start: offset + start, End: offset + end}
}

func title(node ast.Node, body []byte) string {
	switch value := node.(type) {
	case *ast.Text:
		raw := value.Value.Value(body)
		if value.SoftLineBreak() || value.HardLineBreak() {
			return raw + " "
		}

		return raw
	case *ast.CodeSpan:
		return value.Value.Value(body)
	case *ast.AutoLink:
		return value.Label.Value(body)
	}

	var plain strings.Builder
	for child := node.FirstChild(); child != nil; child = child.NextSibling() {
		plain.WriteString(title(child, body))
	}

	return plain.String()
}

func addLink(doc *kb.Page, dst text.SingleLineValue, ref *ast.ReferenceLink, off, pos int) {
	index := linkIndex(dst, ref, pos)
	span := kb.Span{Start: off + index.Start, End: off + index.Stop}
	doc.Links = append(doc.Links, kb.Link{Target: dst.Str(doc.Source[off:]), At: span})
}

func linkIndex(dst text.SingleLineValue, ref *ast.ReferenceLink, pos int) text.Index {
	index := dst.Index()
	if ref != nil && len(ref.Value.Indices()) > 0 {
		indices := ref.Value.Indices()
		index = text.NewIndex(pos, indices[len(indices)-1].Stop+1)
	} else if ref == nil && dst.IsEmpty() {
		index = text.NewIndex(pos, pos)
	}

	return index
}

type fields struct {
	source               []byte
	offset               int
	page                 *kb.Page
	parser               *Parser
	line, column, cursor int
}

func (f *fields) start(node *yaml.Node) int {
	for f.line < node.Line {
		f.cursor += bytes.IndexByte(f.source[f.cursor:], '\n') + 1
		f.line, f.column = f.line+1, 1
	}

	for f.column < node.Column {
		_, size := utf8.DecodeRune(f.source[f.cursor:])
		f.cursor, f.column = f.cursor+size, f.column+1
	}

	return f.cursor
}

func (f *fields) visit(node *yaml.Node, key string, cite bool) int {
	start := f.start(node)
	end := start

	switch node.Kind {
	case yaml.MappingNode:
		for i := 0; i < len(node.Content); i += 2 {
			name := node.Content[i].Value
			end = f.visit(
				node.Content[i+1],
				strings.TrimPrefix(key+"."+name, "."),
				cite && !strings.ContainsAny(name, ".["),
			)
		}
	case yaml.SequenceNode:
		for i, child := range node.Content {
			end = f.visit(child, fmt.Sprintf("%s[%d]", key, i), cite)
		}
	case yaml.DocumentNode, yaml.ScalarNode, yaml.AliasNode:
		end = start + scalarLength(f.source[start:], node)
	}

	if node.Style&yaml.FlowStyle != 0 {
		end += bytes.IndexAny(f.source[end:], "]}") + 1
	}

	if key != "" {
		at := kb.Span{Start: f.offset + start, End: f.offset + end}
		f.page.Fields[key] = at

		if cite {
			f.parser.fieldCitations(f.page, node, key, at)
		}
	}

	return end
}

var yamlQuote = regexp.MustCompile(`(?s)^(?:"(?:[^"\\]|\\.)*"|'(?:[^']|'')*')`)

var yamlPrefixes = regexp.MustCompile(`^(?:[!&][^ \t\r\n]*[ \t\r\n]*)*`)

func scalarLength(src []byte, node *yaml.Node) int {
	if node.Kind == yaml.AliasNode {
		return min(len(src), len(node.Value)+1)
	}

	start := yamlPrefixes.FindIndex(src)[1]
	if node.Style&(yaml.SingleQuotedStyle|yaml.DoubleQuotedStyle) != 0 {
		return start + yamlQuote.FindIndex(src[start:])[1]
	}

	block := node.Style&(yaml.LiteralStyle|yaml.FoldedStyle) != 0
	if block {
		start += bytes.IndexByte(src[start:], '\n') + 1
	}

	end := start
	for part := range strings.FieldsFuncSeq(node.Value, func(r rune) bool { return strings.ContainsRune(" \t\r\n", r) }) {
		end = len(src) - len(bytes.TrimLeft(src[end:], " \t\r\n"))
		if !bytes.HasPrefix(src[end:], []byte(part)) {
			break
		}

		end += len(part)
	}

	if block {
		end = blockEnd(src, end, node.Value)
	}

	return end
}

func blockEnd(src []byte, end int, value string) int {
	for i := len(strings.TrimRight(value, " \t\r\n")); i < len(value); i++ {
		if value[i] == '\n' {
			end += bytes.IndexByte(src[end:], '\n') + 1
		} else if end < len(src) && src[end] == value[i] {
			end++
		}
	}

	return end
}
