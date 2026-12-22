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

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
	"go.yaml.in/yaml/v3"

	"go.tbhb.dev/afakt/internal/domain/kb"
)

func Parse(name string, src []byte) *kb.Page {
	p := &kb.Page{Path: name, Source: src, Data: make(map[string]any), Fields: make(map[string]kb.Span)}
	header, rest, _ := bytes.Cut(src, []byte("\n"))
	if string(bytes.TrimSuffix(header, []byte("\r"))) != "---" {
		p.Unreadable = "Frontmatter must begin on the first line."
		return p
	}
	offset := len(src) - len(rest)
	for line, tail, more := bytes.Cut(rest, []byte("\n")); ; line, tail, more = bytes.Cut(tail, []byte("\n")) {
		if string(bytes.TrimSuffix(line, []byte("\r"))) == "---" {
			end := len(src) - len(line) - len(tail)
			if more {
				end--
			}
			if err := frontmatter(p, src[offset:end], offset); err != nil {
				p.Unreadable = fmt.Sprintf("Frontmatter cannot be read: %v.", err)
			} else {
				markdown(p, len(src)-len(tail))
			}
			return p
		}
		if !more {
			break
		}
	}
	p.Unreadable = "Frontmatter has no closing delimiter."
	return p
}

func frontmatter(p *kb.Page, src []byte, offset int) error {
	var doc yaml.Node
	if err := yaml.Unmarshal(src, &doc); err != nil {
		return fmt.Errorf("invalid YAML: %w", err)
	}
	if len(doc.Content) == 0 {
		return nil
	}
	if err := doc.Decode(&p.Data); err != nil {
		return fmt.Errorf("invalid fields: %w", err)
	}
	f := fields{source: src, offset: offset, spans: p.Fields}
	f.visit(doc.Content[0], "")
	return nil
}

func markdown(p *kb.Page, offset int) {
	body := p.Source[offset:]
	options := parser.DefaultBlockParsers()
	if path.Ext(p.Path) == ".mdx" {
		// JSX blocks must not swallow Markdown on following lines.
		options = append(options[:8], options[9:]...)
	}
	md := goldmark.New(goldmark.WithExtensions(extension.GFM, extension.Footnote),
		goldmark.WithParser(parser.NewParser(parser.WithBlockParsers(options...),
			parser.WithInlineParsers(parser.DefaultInlineParsers()...),
			parser.WithParagraphTransformers(parser.DefaultParagraphTransformers()...))))
	root := md.Parser().Parse(text.NewReader(body))
	_ = ast.Walk(root, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch node := n.(type) {
		case *ast.Heading:
			p.Headings = append(p.Headings, heading(node, body, offset))
		case *ast.Link:
			addLink(p, body, node.Destination, offset, node.Pos())
		case *ast.Image:
			addLink(p, body, node.Destination, offset, node.Pos())
		case *ast.AutoLink:
			addLink(p, body, node.Label(body), offset, node.Pos())
		}
		return ast.WalkContinue, nil
	})
}

func heading(n *ast.Heading, body []byte, offset int) kb.Heading {
	start := max(n.Pos(), 0)
	end := start
	if n.Lines().Len() > 0 {
		end = n.Lines().At(n.Lines().Len() - 1).Stop
	}
	if i := bytes.IndexByte(body[end:], '\n'); i >= 0 {
		end += i
	} else {
		end = len(body)
	}
	if start < len(body) && body[start] != '#' && end < len(body) {
		next, _, _ := bytes.Cut(body[end+1:], []byte("\n"))
		end += 1 + len(next)
	}
	end = len(bytes.TrimRight(body[:end], "\r\n"))
	var title strings.Builder
	_ = ast.Walk(n, func(child ast.Node, entering bool) (ast.WalkStatus, error) {
		if entering {
			switch v := child.(type) {
			case *ast.Text:
				title.Write(util.ResolveEntityNames(util.ResolveNumericReferences(util.UnescapePunctuations(v.Value(body)))))
				if v.SoftLineBreak() || v.HardLineBreak() {
					title.WriteByte(' ')
				}
			case *ast.String:
				title.Write(v.Value)
			case *ast.AutoLink:
				title.Write(v.Label(body))
			}
		}
		return ast.WalkContinue, nil
	})
	return kb.Heading{Level: n.Level, Title: strings.TrimSpace(title.String()), At: kb.Span{Start: offset + start, End: offset + end}}
}

// Goldmark's destination slices point into the input, including reference definitions.
func addLink(p *kb.Page, body, target []byte, offset, position int) {
	start := max(position, 0)
	if len(target) > 0 {
		for i := 0; i < len(body); {
			j := bytes.Index(body[i:], target)
			if j < 0 {
				break
			}
			i += j
			if &body[i] == &target[0] {
				start = i
				break
			}
			i++
		}
	} else {
		if i := bytes.Index(body[start:], []byte("](")); i >= 0 {
			start += i + 2
		}
	}
	p.Links = append(p.Links, kb.Link{Target: string(target), At: kb.Span{Start: offset + start, End: offset + min(start+len(target), len(body))}})
}
