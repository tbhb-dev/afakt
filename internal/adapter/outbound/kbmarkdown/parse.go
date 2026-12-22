// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package kbmarkdown reads YAML metadata and CommonMark with GFM and footnotes.
// For MDX it reads Markdown, ignoring JSX attributes and JavaScript semantics.
package kbmarkdown

import (
	"bytes"
	"fmt"
	"path"
	"strings"
	"unicode/utf8"

	"github.com/yuin/goldmark/v2/ast"
	"github.com/yuin/goldmark/v2/extension"
	"github.com/yuin/goldmark/v2/parser"
	"github.com/yuin/goldmark/v2/text"
	"github.com/yuin/goldmark/v2/util"
	"go.yaml.in/yaml/v3"

	"go.tbhb.dev/afakt/internal/domain/kb"
)

// Parse reads a page and records byte positions relative to src.
func Parse(name string, src []byte) *kb.Page {
	page := new(kb.Page)
	page.Path, page.Source = name, src
	header, rest, _ := bytes.Cut(src, []byte("\n"))

	if string(bytes.TrimSuffix(header, []byte("\r"))) != "---" {
		page.Unreadable = "Frontmatter must begin on the first line."

		return page
	}

	start := len(src) - len(rest)
	end := start

	for line := range bytes.Lines(rest) {
		if string(bytes.TrimRight(line, "\r\n")) == "---" {
			if frontmatter(page, src[start:end], start) {
				markdown(page, end+len(line))
			}

			return page
		}

		end += len(line)
	}

	page.Unreadable = "Frontmatter has no closing delimiter."

	return page
}

func frontmatter(page *kb.Page, src []byte, offset int) bool {
	if bytes.ContainsAny(src, "\u0085\u2028\u2029") ||
		bytes.Contains(bytes.ReplaceAll(src, []byte("\r\n"), nil), []byte("\r")) {
		page.Unreadable = "Frontmatter contains unsupported line breaks."

		return false
	}

	var doc yaml.Node

	err := yaml.Unmarshal(src, &doc)
	if err == nil {
		err = doc.Decode(&page.Data)
	}

	if err != nil {
		page.Unreadable = fmt.Sprintf("Frontmatter contains invalid YAML: %v.", err)

		return false
	}

	page.Fields = make(map[string]kb.Span)
	if len(doc.Content) > 0 {
		f := fields{source: src, offset: offset, spans: page.Fields, line: 1, column: 1, cursor: 0}
		f.visit(doc.Content[0], "")
	}

	return true
}

func markdown(page *kb.Page, offset int) {
	body := page.Source[offset:]
	options := []parser.Option{
		parser.WithExtensions(extension.NewGFMParser(), extension.NewFootnoteParser()),
	}

	if path.Ext(page.Path) == ".mdx" {
		body = maskAttributes(body)

		options = append(options, mdxOptions()...)
	}

	root := parser.New(options...).Parse(body)

	_ = ast.Walk(root, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}

		switch node := n.(type) {
		case *ast.Heading:
			page.Headings = append(page.Headings, kb.Heading{
				Level: node.Level,
				Title: strings.TrimSpace(title(node, body)),
				At:    headingSpan(node, body, offset),
			})
		case *ast.Link:
			addLink(page, body, node.Destination, node.Reference, offset, node.Pos())
		case *ast.Image:
			addLink(page, body, node.Destination, node.Reference, offset, node.Pos())
		case *ast.AutoLink:
			addLink(page, body, node.Label, nil, offset, node.Pos())
		}

		return ast.WalkContinue, nil
	})
}

// mdxOptions retains CommonMark's inline and paragraph parsers, omitting
// the HTML block parser, which consumes Markdown inside JSX.
func mdxOptions() []parser.Option {
	blocks := []parser.BlockParser{
		parser.NewSetextHeadingParser(),
		parser.NewThematicBreakParser(),
		parser.NewListParser(),
		parser.NewListItemParser(),
		parser.NewCodeBlockParser(),
		parser.NewATXHeadingParser(),
		parser.NewFencedCodeBlockParser(),
		parser.NewBlockquoteParser(),
		nil, // HTML block parser
		parser.NewParagraphParser(),
	}

	const priorityStep = 100

	var prioritized []util.PrioritizedValue[parser.BlockParser]

	for i, block := range blocks {
		if block != nil {
			prioritized = append(prioritized, util.Prioritized(block, priorityStep*(i+1)))
		}
	}

	common := parser.NewCommonMark().ParserOptions(new(parser.Config))

	return append(
		[]parser.Option{parser.WithDefaultParsers(false), parser.WithBlockParsers(prioritized...)},
		common[1:]...,
	)
}

func headingSpan(node *ast.Heading, body []byte, offset int) kb.Span {
	start := node.Pos()

	end := start
	if lines := node.Source(); len(lines) > 0 {
		end = lines[len(lines)-1].Stop
	}

	end -= len(body[:end]) - len(bytes.TrimRight(body[:end], "\r\n"))
	line, rest, more := bytes.Cut(body[end:], []byte("\n"))
	end += len(line)

	if node.HeadingKind == ast.HeadingKindSetext && more {
		underline, _, _ := bytes.Cut(rest, []byte("\n"))
		end += 1 + len(underline)
	}

	return kb.Span{
		Start: offset + start,
		End:   offset + max(start, len(bytes.TrimRight(body[:end], "\r\n"))),
	}
}

func title(node ast.Node, body []byte) string {
	var plain strings.Builder

	_ = ast.Walk(node, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if entering {
			switch value := n.(type) {
			case *ast.Text:
				plain.WriteString(value.Value.Value(body))

				if value.SoftLineBreak() || value.HardLineBreak() {
					plain.WriteByte(' ')
				}
			case *ast.CodeSpan:
				plain.WriteString(value.Value.Value(body))
			case *ast.AutoLink:
				plain.WriteString(value.Label.Value(body))
			}
		}

		return ast.WalkContinue, nil
	})

	return plain.String()
}

func addLink(
	page *kb.Page,
	body []byte,
	target text.SingleLineValue,
	ref *ast.ReferenceLink,
	offset, position int,
) {
	index := target.Index()
	if ref != nil {
		indices := ref.Value.Indices()
		if len(indices) > 0 {
			index = text.NewIndex(position, indices[len(indices)-1].Stop+1)
		}
	} else if target.IsOwned() {
		start := position
		if i := bytes.Index(body[position:], []byte("](")); i >= 0 {
			start = len(body) - len(bytes.TrimLeft(body[position+i+2:], " \t\r\n"))
		}

		index = text.NewIndex(start, start)
	}

	page.Links = append(
		page.Links,
		kb.Link{
			Target: target.Str(page.Source[offset:]),
			At:     kb.Span{Start: offset + index.Start, End: offset + index.Stop},
		},
	)
}

// maskAttributes preserves tag names and delimiters so the inline HTML parser
// can still recognize tags. Attribute text cannot become Markdown.
func maskAttributes(src []byte) []byte {
	body := bytes.Clone(src)
	for pos := 0; pos+1 < len(body); pos++ {
		if body[pos] != '<' || !util.IsAlphaNumeric(body[pos+1]) {
			continue
		}

		start := tagNameEnd(body, pos+1)

		if start == len(body) || !strings.ContainsRune(" \t\r\n/", rune(body[start])) {
			continue
		}

		pos = attributeEnd(body, start)
		if pos == len(body) {
			break
		}

		for j := start; j < pos; j++ {
			if body[j] != '\n' && body[j] != '\r' {
				body[j] = ' '
			}
		}
	}

	return body
}

func tagNameEnd(body []byte, start int) int {
	for start < len(body) && (util.IsAlphaNumeric(body[start]) || strings.ContainsRune("._:-", rune(body[start]))) {
		start++
	}

	return start
}

func attributeEnd(body []byte, start int) int {
	depth := 0

	for pos := start; pos < len(body); pos++ {
		switch body[pos] {
		case '\'', '"', '`':
			pos = attributeQuoteEnd(body, pos, depth > 0)
		case '{':
			depth++
		case '}':
			depth--
		case '>':
			if depth == 0 {
				return pos
			}
		}
	}

	return len(body)
}

func attributeQuoteEnd(body []byte, start int, expression bool) int {
	for pos := start + 1; pos < len(body); pos++ {
		if expression && body[pos] == '\\' {
			pos++
		} else if body[pos] == body[start] {
			return pos
		}
	}

	return len(body)
}

type fields struct {
	source               []byte
	offset               int
	spans                map[string]kb.Span
	line, column, cursor int
}

func (f *fields) start(node *yaml.Node) int {
	for f.line < node.Line {
		f.cursor += bytes.IndexByte(f.source[f.cursor:], '\n') + 1
		f.line++
		f.column = 1
	}

	for f.column < node.Column {
		_, size := utf8.DecodeRune(f.source[f.cursor:])
		f.cursor += size
		f.column++
	}

	return f.cursor
}

func (f *fields) visit(node *yaml.Node, key string) int {
	start := f.start(node)
	end := start

	switch node.Kind {
	case yaml.MappingNode:
		for i := 0; i < len(node.Content); i += 2 {
			end = f.visit(node.Content[i+1], strings.TrimPrefix(key+"."+node.Content[i].Value, "."))
		}
	case yaml.SequenceNode:
		for i, child := range node.Content {
			end = f.visit(child, fmt.Sprintf("%s[%d]", key, i))
		}
	case yaml.DocumentNode, yaml.ScalarNode, yaml.AliasNode:
		end = start + scalarLength(f.source[start:], node)
	}

	if node.Style&yaml.FlowStyle != 0 {
		end += bytes.IndexAny(f.source[end:], "]}") + 1
	}

	if key != "" {
		f.spans[key] = kb.Span{Start: f.offset + start, End: f.offset + end}
	}

	return end
}

func scalarLength(src []byte, node *yaml.Node) int {
	if node.Kind == yaml.AliasNode {
		return min(len(src), len(node.Value)+1)
	}

	start := scalarStart(src)

	switch {
	case node.Style&(yaml.SingleQuotedStyle|yaml.DoubleQuotedStyle) != 0:
		return start + quotedLength(src[start:])
	case node.Style&(yaml.LiteralStyle|yaml.FoldedStyle) != 0:
		return start + blockLength(src[start:])
	}

	return start + plainLength(src[start:], node.Value)
}

func scalarStart(src []byte) int {
	start := 0
	for start < len(src) && (src[start] == '!' || src[start] == '&') {
		end := bytes.IndexAny(src[start:], " \t\r\n")
		if end < 0 {
			return len(src)
		}

		start = len(src) - len(bytes.TrimLeft(src[start+end:], " \t\r\n"))
	}

	return start
}

// Plain scalars fold line breaks into whitespace.
func plainLength(src []byte, value string) int {
	end := 0
	for part := range strings.FieldsFuncSeq(value, func(r rune) bool {
		return strings.ContainsRune(" \t\r\n", r)
	}) {
		end = len(src) - len(bytes.TrimLeft(src[end:], " \t\r\n"))
		if !bytes.HasPrefix(src[end:], []byte(part)) {
			break
		}

		end += len(part)
	}

	return end
}

func quotedLength(src []byte) int {
	if len(src) == 0 {
		return 0
	}

	quote := src[0]
	for pos := 1; pos < len(src); pos++ {
		switch {
		case quote == '"' && src[pos] == '\\':
			pos++
		case quote == '\'' && src[pos] == quote && pos+1 < len(src) && src[pos+1] == quote:
			pos++
		case src[pos] == quote:
			return pos + 1
		}
	}

	return len(src)
}

func blockLength(src []byte) int {
	end := bytes.IndexByte(src, '\n') + 1
	if end == 0 {
		return len(src)
	}

	indent := 0

	for line := range bytes.Lines(src[end:]) {
		trimmed := bytes.TrimLeft(line, " ")

		spaces := len(line) - len(trimmed)
		if len(bytes.TrimSpace(trimmed)) != 0 {
			if indent == 0 {
				indent = spaces
			}

			if spaces == 0 || spaces < indent {
				break
			}
		}

		end += len(line)
	}

	return end
}
