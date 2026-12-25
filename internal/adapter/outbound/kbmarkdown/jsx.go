// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package kbmarkdown

import (
	"bytes"
	"slices"
	"strings"

	"github.com/yuin/goldmark/v2/ast"
	"github.com/yuin/goldmark/v2/text"
)

// maskAttributes replaces attributes and the text of comments, including their
// internal line breaks, with spaces. Collapsing those breaks prevents the block
// parser from interpreting their contents as headings or paragraph boundaries.
// All byte offsets stay relative to the original source.
func maskAttributes(body []byte, root ast.Node) []byte {
	var masked []byte

	code := codeRanges(root)

	for pos := 0; pos < len(body); {
		next := bytes.IndexAny(body[pos:], "<{")
		if next < 0 {
			break
		}

		pos += next

		code, next = advancePastCode(code, pos)
		if next > pos {
			pos = next

			continue
		}

		if escaped(body, pos) {
			pos++

			continue
		}

		start, end, ok := commentText(body, pos)
		if body[pos] == '<' {
			start, end, ok = tagAttributes(body, pos+1)
		}

		// Even on failure, do not rescan the contents of an ambiguous
		// candidate. They remain unchanged for Markdown to interpret.
		pos = max(pos+1, end)

		if !ok {
			continue
		}

		masked = maskRange(body, masked, start, end)
		code = discardCodeBefore(code, end)
	}

	return masked
}

func advancePastCode(code []text.Index, pos int) ([]text.Index, int) {
	for len(code) > 0 && code[0].Start <= pos {
		pos = max(pos, code[0].Stop)
		code = code[1:]
	}

	return code, pos
}

// Code delimiters that began within a masked attribute are not Markdown.
func discardCodeBefore(code []text.Index, end int) []text.Index {
	for len(code) > 0 && code[0].Start < end {
		code = code[1:]
	}

	return code
}

func maskRange(body, masked []byte, start, end int) []byte {
	if masked == nil {
		masked = bytes.Clone(body)
	}

	for i := start; i < end; i++ {
		masked[i] = ' '
	}

	return masked
}

func codeRanges(root ast.Node) []text.Index {
	var ranges []text.Index

	_ = ast.Walk(root, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}

		switch node := n.(type) {
		case *ast.CodeSpan:
			ranges = append(ranges, node.Value.Index())
		case *ast.CodeBlock:
			end := max(node.Pos(), node.Info.Index().Stop)
			if lines := node.Value.Segments(); len(lines) > 0 {
				end = lines[len(lines)-1].Stop
			}

			ranges = append(ranges, text.NewIndex(node.Pos(), end))
		}

		return ast.WalkContinue, nil
	})

	slices.SortFunc(ranges, func(a, b text.Index) int { return a.Start - b.Start })

	return ranges
}

// commentText finds the text of a comment that an expression starts with.
func commentText(src []byte, pos int) (int, int, bool) {
	text, found := bytes.CutPrefix(src[pos:], []byte("{/*"))
	if !found {
		return pos, pos, false
	}

	start := len(src) - len(text)

	end := bytes.Index(text, []byte("*/"))
	if end < 0 {
		return start, len(src), false
	}

	return start, start + end, true
}

// tagAttributes accepts opening JSX tags with whitespace-separated attributes.
// Any syntax it does not recognize is left to Markdown.
func tagAttributes(src []byte, pos int) (int, int, bool) {
	if pos == len(src) || !nameStart(src[pos]) {
		return pos, pos, false
	}

	start := nameEnd(src, pos)

	pos = start
	for pos < len(src) {
		next := skipSpace(src, pos)
		if next == len(src) {
			return start, next, false
		}

		if src[next] == '>' || bytes.HasPrefix(src[next:], []byte("/>")) {
			return start, next, pos > start
		}

		if next == pos {
			return start, pos, false
		}

		var valid bool

		pos, valid = attribute(src, next)
		if !valid {
			return start, pos, false
		}
	}

	return start, pos, false
}

func attribute(src []byte, pos int) (int, bool) {
	if bytes.HasPrefix(src[pos:], []byte("{...")) {
		return expressionEnd(src, pos)
	}

	if !nameStart(src[pos]) {
		return pos, false
	}

	end := nameEnd(src, pos)

	pos = skipSpace(src, end)
	if pos == len(src) || src[pos] != '=' {
		return end, true
	}

	pos = skipSpace(src, pos+1)
	if pos == len(src) {
		return pos, false
	}

	switch src[pos] {
	case '{':
		return expressionEnd(src, pos)
	case '"', '\'':
		return quotedEnd(src, pos)
	default:
		return pos, false
	}
}

func nameStart(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == '_' || c == '$'
}

func nameEnd(src []byte, pos int) int {
	for pos < len(src) {
		c := src[pos]
		if !nameStart(c) && (c < '0' || c > '9') && c != '-' && c != '.' && c != ':' {
			break
		}

		pos++
	}

	return pos
}

func skipSpace(src []byte, pos int) int {
	for pos < len(src) && strings.IndexByte(" \t\r\n", src[pos]) >= 0 {
		pos++
	}

	return pos
}

func escaped(src []byte, pos int) bool {
	start := pos
	for pos > 0 && src[pos-1] == '\\' {
		pos--
	}

	return (start-pos)%2 != 0
}

func quotedEnd(src []byte, pos int) (int, bool) {
	quote := src[pos]
	for pos++; pos < len(src); pos++ {
		if src[pos] == quote {
			return pos + 1, true
		}
	}

	return pos, false
}

// expressionEnd tracks braces, JavaScript strings, and template interpolations
// without recursion or restarting a scan at nested opening delimiters.
func expressionEnd(src []byte, pos int) (int, bool) {
	stack := []byte{'}'}

	for pos++; pos < len(src); pos++ {
		token := src[pos]
		top := stack[len(stack)-1]

		switch {
		case token == top:
			stack = stack[:len(stack)-1]
			if len(stack) == 0 {
				return pos + 1, true
			}
		case top != '}' && token == '\\':
			pos++
		case top == '`' && bytes.HasPrefix(src[pos:], []byte("${")):
			stack = append(stack, '}')
			pos++
		case top == '}':
			if closer := expressionCloser(token); closer != 0 {
				stack = append(stack, closer)
			}
		}
	}

	return len(src), false
}

func expressionCloser(ch byte) byte {
	switch ch {
	case '{':
		return '}'
	case '"', '\'', '`':
		return ch
	default:
		return 0
	}
}
