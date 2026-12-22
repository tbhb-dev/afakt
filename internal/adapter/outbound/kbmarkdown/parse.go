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

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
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
		fields{source: src, offset: offset, spans: page.Fields}.visit(doc.Content[0], "")
	}

	return true
}

func markdown(page *kb.Page, offset int) {
	options := parser.DefaultBlockParsers()
	if path.Ext(page.Path) == ".mdx" {
		// Allow Markdown through JSX blocks by omitting the HTML block parser.
		options = append(options[:8], options[9:]...)
	}

	md := goldmark.New(goldmark.WithExtensions(extension.GFM, extension.Footnote),
		goldmark.WithParser(parser.NewParser(parser.WithBlockParsers(options...),
			parser.WithInlineParsers(parser.DefaultInlineParsers()...),
			parser.WithParagraphTransformers(parser.DefaultParagraphTransformers()...))))
	body := page.Source[offset:]
	root := md.Parser().Parse(text.NewReader(body))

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
			addLink(page, body, node.Destination, offset, node.Pos())
		case *ast.Image:
			addLink(page, body, node.Destination, offset, node.Pos())
		case *ast.AutoLink:
			addLink(page, body, node.Label(body), offset, node.Pos())
		}

		return ast.WalkContinue, nil
	})
}

func headingSpan(node *ast.Heading, body []byte, offset int) kb.Span {
	start := min(max(node.Pos(), 0), len(body))
	end := start

	if node.Lines().Len() > 0 {
		end = min(node.Lines().At(node.Lines().Len()-1).Stop, len(body))
	}

	end = max(start, len(bytes.TrimRight(body[:end], "\r\n")))
	line, rest, more := bytes.Cut(body[end:], []byte("\n"))
	end += len(line)

	if node.Lines().Len() > 0 && node.Lines().At(0).Start == start && more {
		underline, _, _ := bytes.Cut(rest, []byte("\n"))
		end += 1 + len(underline)
	}

	end = max(start, len(bytes.TrimRight(body[:end], "\r\n")))

	return kb.Span{Start: offset + start, End: offset + end}
}

func title(node ast.Node, body []byte) string {
	switch value := node.(type) {
	case *ast.Text:
		raw := value.Value(body)
		if !value.IsRaw() {
			raw = util.ResolveEntityNames(
				util.ResolveNumericReferences(util.UnescapePunctuations(raw)),
			)
		}

		if value.SoftLineBreak() || value.HardLineBreak() || bytes.HasSuffix(raw, []byte("\n")) {
			return strings.TrimRight(string(raw), "\r\n") + " "
		}

		return string(raw)
	case *ast.String:
		return string(value.Value)
	case *ast.AutoLink:
		return string(value.Label(body))
	}

	var plain strings.Builder

	for child := node.FirstChild(); child != nil; child = child.NextSibling() {
		plain.WriteString(title(child, body))
	}

	return plain.String()
}

// Goldmark normally retains destination slices into the original input, even
// for reference links. Locate that particular occurrence of the destination.
func addLink(page *kb.Page, body, target []byte, offset, position int) {
	start := min(max(position, 0), len(body))
	if cap(target) > 0 {
		for index := range body {
			if &body[index] == &target[:1][0] {
				start = index

				break
			}
		}
	} else if index := bytes.Index(body[start:], []byte("](")); index >= 0 {
		start = len(body) - len(bytes.TrimLeft(body[start+index+len("]("):], " \t\r\n<"))
	}

	span := kb.Span{Start: offset + start, End: offset + min(start+len(target), len(body))}
	page.Links = append(page.Links, kb.Link{Target: string(target), At: span})
}

type fields struct {
	source []byte
	offset int
	spans  map[string]kb.Span
}

func (f fields) start(node *yaml.Node) int {
	remaining := f.source
	for range node.Line - 1 {
		remaining = remaining[bytes.IndexByte(remaining, '\n')+1:]
	}

	for range node.Column - 1 {
		_, size := utf8.DecodeRune(remaining)
		remaining = remaining[size:]
	}

	return len(f.source) - len(remaining)
}

func (f fields) visit(node *yaml.Node, key string) int {
	start := f.start(node)
	end := start

	switch node.Kind {
	case yaml.MappingNode:
		for i := 0; i < len(node.Content); i += 2 {
			name := strings.TrimPrefix(key+"."+node.Content[i].Value, ".")
			end = f.visit(node.Content[i+1], name)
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

	if node.Style == 0 && strings.HasPrefix(string(src), node.Value) {
		return len(node.Value)
	}

	// yaml.v3 exposes starting coordinates only. Reparse token boundaries
	// until the original scalar spelling decodes to the same node value.
	for end := 1; end <= len(src); end++ {
		if end < len(src) && (!bytes.ContainsAny(src[end-1:end+1], " \t\r\n,]}#") ||
			bytes.HasPrefix(src[end-1:], []byte("\r\n"))) {
			continue
		}

		var decoded string

		err := yaml.Unmarshal(src[:end], &decoded)
		if err == nil && decoded == node.Value {
			return end
		}
	}

	return min(len(src), len(node.Value))
}
