// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package kbmarkdown

import (
	"bytes"
	"iter"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/yuin/goldmark/v2/ast"
	"go.yaml.in/yaml/v3"

	"go.tbhb.dev/afakt/internal/modules/knowledge/internal/domain"
)

// Keep the ID grammar aligned with docs/cue/rules.cue. Tokenize first so that
// an ID embedded in a longer identifier cannot match.
const ruleIDPattern = `[a-z][a-z0-9]*(-[a-z0-9]+)*-[0-9]{3}`

var (
	ruleID     = regexp.MustCompile(`^` + ruleIDPattern + `$`)
	identifier = regexp.MustCompile(`[A-Za-z0-9_/-]+(\.[A-Za-z0-9_/-]+)*`)
	topicRoute = regexp.MustCompile(
		`^/knowledge/(engineering|design)/rules/[-a-z0-9]+(/[-a-z0-9]+)*(/index\.md)?$`,
	)
	ruleTextField = regexp.MustCompile(
		`^x-afakt-(scope|exceptions\[[0-9]+\]|rules\.` + ruleIDPattern +
			`\.(rule|reason|verification\[[0-9]+\]\.shows))$`,
	)
)

func codeCitations(node *ast.CodeSpan, body []byte, linkedRule string) iter.Seq[domain.Citation] {
	return func(yield func(domain.Citation) bool) {
		for _, index := range node.Value.Indices() {
			for _, match := range identifier.FindAllIndex(body[index.Start:index.Stop], -1) {
				span := domain.Span{Start: index.Start + match[0], End: index.Start + match[1]}
				token := body[span.Start:span.End]

				if !ruleID.Match(token) {
					continue
				}

				citation := domain.Citation{
					ID: string(token), At: span, Key: "", InCode: string(token) != linkedRule,
				}
				if !yield(citation) {
					return
				}
			}
		}
	}
}

func enclosingLinkRule(node ast.Node, body []byte, source string, sameTopic bool) string {
	for parent := node.Parent(); parent != nil; parent = parent.Parent() {
		if link, ok := parent.(*ast.Link); ok {
			return linkRuleID(link.Destination.Str(body), source, sameTopic)
		}
	}

	return ""
}

func nodeCitations(
	element ast.Node, body []byte, source string, sameTopic bool,
) iter.Seq[domain.Citation] {
	return func(yield func(domain.Citation) bool) {
		switch node := element.(type) {
		case *ast.CodeSpan:
			codeCitations(node, body, enclosingLinkRule(node, body, source, sameTopic))(yield)
		case *ast.Link:
			linkCitations(node, body, source, sameTopic, yield)
		}
	}
}

func linkCitations(
	node *ast.Link, body []byte, source string, sameTopic bool, yield func(domain.Citation) bool,
) {
	rule := linkRuleID(node.Destination.Str(body), source, sameTopic)
	if rule == "" || codeLabelHasID(node, body, rule) {
		return
	}

	if visible, ok := textLabelCitation(node, body); ok && (!yield(visible) || visible.ID == rule) {
		return
	}

	index := linkIndex(node.Destination, node.Reference, node.Pos())
	if node.Reference == nil {
		index.Start = index.Stop - len(rule)
	}

	yield(domain.Citation{
		ID: rule, At: domain.Span{Start: index.Start, End: index.Stop}, Key: "", InCode: false,
	})
}

func linkRuleID(destination, source string, sameTopic bool) string {
	target, rule, _ := strings.Cut(destination, "#")
	local, err := url.Parse(target)

	if err != nil || !ruleID.MatchString(rule) || local.IsAbs() || strings.HasPrefix(target, "//") {
		return ""
	}

	if target == "" && sameTopic || topicRoute.MatchString(path.Clean(local.Path)) ||
		ruleFileLink(source, local.Path) {
		return rule
	}

	return ""
}

func ruleFileLink(source, target string) bool {
	resolved := path.Clean(target)
	if !path.IsAbs(target) {
		resolved = path.Join(path.Dir(source), target)
	}

	return path.Ext(resolved) == yamlExt &&
		strings.HasPrefix(strings.TrimPrefix(resolved, "/"), "docs/src/rules/")
}

func codeLabelHasID(node *ast.Link, body []byte, rule string) bool {
	// An inline code label is already collected by the main walk.
	found := false
	_ = ast.Walk(node, func(child ast.Node, entering bool) (ast.WalkStatus, error) {
		if code, ok := child.(*ast.CodeSpan); entering && ok {
			for citation := range codeCitations(code, body, "") {
				if citation.ID == rule {
					found = true

					return ast.WalkStop, nil
				}
			}
		}

		return ast.WalkContinue, nil
	})

	return found
}

func textLabelCitation(node *ast.Link, body []byte) (domain.Citation, bool) {
	var citation domain.Citation

	for child := node.FirstChild(); child != nil && child.NextSibling() == nil; child = child.FirstChild() {
		if label, ok := child.(*ast.Text); ok {
			index := label.Value.Index()
			citation.ID = label.Value.Str(body)
			citation.At = domain.Span{Start: index.Start, End: index.Stop}

			return citation, ruleID.MatchString(citation.ID)
		}
	}

	return citation, false
}

func citationScalar(node *yaml.Node, key string, rules bool) *yaml.Node {
	if key != "title" && key != "description" && (!rules || !ruleTextField.MatchString(key)) {
		return nil
	}

	if node.Kind == yaml.AliasNode {
		node = node.Alias
	}

	if node.Kind != yaml.ScalarNode || node.ShortTag() != "!!str" ||
		!strings.ContainsAny(node.Value, "`#") {
		return nil
	}

	return node
}

func (p *Parser) fieldCitations(
	page *domain.Page,
	node *yaml.Node,
	key string,
	span domain.Span,
) {
	record := path.Ext(page.Path) == yamlExt
	rules := record && page.Type() == "Rules"

	if record && !rules {
		return
	}

	scalar := citationScalar(node, key, rules)
	if scalar == nil {
		return
	}

	root, body := p.parseMarkdown([]byte(scalar.Value), path.Ext(page.Path) == ".mdx")
	first := len(page.Citations)

	_ = ast.Walk(root, func(element ast.Node, entering bool) (ast.WalkStatus, error) {
		if entering {
			page.Citations = slices.AppendSeq(
				page.Citations, nodeCitations(element, body, page.Path, rules),
			)
		}

		return ast.WalkContinue, nil
	})

	var positions []int

	if first < len(page.Citations) && node.Kind == yaml.ScalarNode {
		raw := page.Source[span.Start:span.End]
		positions = scalarPositions(raw, []byte(scalar.Value), scalar.Style)
	}

	for i := first; i < len(page.Citations); i++ {
		citation := &page.Citations[i]
		citation.Key = key
		token := body[citation.At.Start] != '['
		citation.At = scalarCitationSpan(citation.At, span, positions, token)
	}
}

func scalarCitationSpan(location, field domain.Span, positions []int, token bool) domain.Span {
	if len(positions) == 0 {
		return field
	}

	start, end := positions[location.Start]-1, positions[location.End-1]
	if start < 0 || start >= end || token && end-start != location.End-location.Start {
		return field
	}

	return domain.Span{Start: field.Start + start, End: field.Start + end}
}

func scalarContent(raw []byte, style yaml.Style) (int, int) {
	start, end := yamlPrefixes.FindIndex(raw)[1], len(raw)

	switch {
	case style&(yaml.SingleQuotedStyle|yaml.DoubleQuotedStyle) != 0:
		return start + 1, end - 1
	case style&(yaml.LiteralStyle|yaml.FoldedStyle) != 0:
		return start + bytes.IndexByte(raw[start:], '\n') + 1, end
	}

	return start, end
}

// Align non-whitespace bytes in the raw and decoded scalars. YAML folds line
// breaks and strips indentation. Keep a zero position for each escaped byte.
func scalarPositions(raw, decoded []byte, style yaml.Style) []int {
	start, end := scalarContent(raw, style)
	positions := make([]int, len(decoded))
	quoted := string(raw[:end])

	for source, offset := start, 0; source < end; {
		source, offset = skipSpace(raw[:end], source), skipSpace(decoded, offset)
		if source == end {
			break
		}

		switch {
		case style&yaml.DoubleQuotedStyle != 0 && raw[source] == '\\':
			escape, tail := yamlEscape(quoted[source:])
			if !bytes.HasPrefix(decoded[offset:], []byte(escape)) {
				return positions
			}

			offset += len(escape)
			source = end - len(tail)

			continue
		case style&yaml.SingleQuotedStyle != 0 && raw[source] == '\'':
			source++
		}

		if offset == len(decoded) || raw[source] != decoded[offset] {
			break
		}

		positions[offset] = source + 1
		source, offset = source+1, offset+1
	}

	return positions
}

func yamlEscape(src string) (string, string) {
	extra := map[byte]string{
		'0': "\x00", 'e': "\x1b", 'N': "\u0085", '_': "\u00a0", 'L': "\u2028", 'P': "\u2029",
		' ': "", '\t': "", '\r': "", '\n': "", '\'': "'",
	}
	if decoded, ok := extra[src[1]]; ok {
		return decoded, src[2:]
	}

	decoded, _, tail, err := strconv.UnquoteChar(src, '"')
	if err != nil {
		return "", src[2:]
	}

	if strings.ContainsRune(" \t\r\n", decoded) {
		return "", tail
	}

	return string(decoded), tail
}
