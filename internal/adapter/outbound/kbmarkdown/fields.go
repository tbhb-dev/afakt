// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package kbmarkdown

import (
	"bytes"
	"fmt"
	"strings"
	"unicode/utf8"

	"go.yaml.in/yaml/v3"

	"go.tbhb.dev/afakt/internal/domain/kb"
)

type fields struct {
	source []byte
	offset int
	spans  map[string]kb.Span
}

func (f fields) start(n *yaml.Node) int {
	s := f.source
	for range n.Line - 1 {
		_, s, _ = bytes.Cut(s, []byte("\n"))
	}
	for range n.Column - 1 {
		_, size := utf8.DecodeRune(s)
		s = s[size:]
	}
	return len(f.source) - len(s)
}

func (f fields) visit(n *yaml.Node, key string) int {
	start := f.start(n)
	end := start
	switch n.Kind {
	case yaml.MappingNode:
		for i := 0; i < len(n.Content); i += 2 {
			name := n.Content[i].Value
			if key != "" {
				name = key + "." + name
			}
			end = f.visit(n.Content[i+1], name)
		}
	case yaml.SequenceNode:
		for i, child := range n.Content {
			end = f.visit(child, fmt.Sprintf("%s[%d]", key, i))
		}
	case yaml.ScalarNode, yaml.AliasNode:
		end = start + scalarLength(f.source[start:], n)
	}
	if n.Style&yaml.FlowStyle != 0 {
		if i := bytes.IndexAny(f.source[end:], "]}"); i >= 0 {
			end += i + 1
		}
	}
	if key != "" {
		f.spans[key] = kb.Span{Start: f.offset + start, End: f.offset + end}
	}
	return end
}

func scalarLength(src []byte, n *yaml.Node) int {
	if len(src) == 0 {
		return 0
	}
	if n.Kind == yaml.AliasNode {
		return min(len(src), len(n.Value)+1)
	}
	if n.Style&(yaml.SingleQuotedStyle|yaml.DoubleQuotedStyle) != 0 {
		for i := 1; i < len(src); i++ {
			if src[0] == '"' && src[i] == '\\' || src[0] == '\'' && src[i] == '\'' && i+1 < len(src) && src[i+1] == '\'' {
				i++
				continue
			}
			if src[i] == src[0] {
				return i + 1
			}
		}
	}
	if strings.HasPrefix(string(src), n.Value) {
		return len(n.Value)
	}
	// Folded values may cross lines. Find the shortest source prefix
	// that decodes to the same scalar.
	for i := 1; i <= len(src); i++ {
		if i < len(src) && !bytes.ContainsRune([]byte(" \t\r\n,]}#"), rune(src[i])) {
			continue
		}
		var value yaml.Node
		if yaml.Unmarshal(src[:i], &value) == nil && len(value.Content) == 1 && value.Content[0].Value == n.Value {
			return i
		}
	}
	return min(len(src), len(n.Value))
}
