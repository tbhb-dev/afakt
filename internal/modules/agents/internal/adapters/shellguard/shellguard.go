// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package shellguard finds the calls in Bash source without running it.
package shellguard

import (
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"

	"mvdan.cc/sh/v3/syntax"

	"go.tbhb.dev/afakt/internal/modules/agents"
	"go.tbhb.dev/afakt/internal/modules/agents/internal/domain"
)

var (
	escaped       = regexp.MustCompile(`(?s)\\(.)`)
	quotedEscaped = regexp.MustCompile("\\\\([$`\"\\\\])")
)

// Refused returns the first call that the JSON list doesn't allow, the whole text
// if it isn't Bash, or an empty string. It fails without a valid list.
func Refused(list, text string) (string, error) {
	allowed, err := agents.ParseAllowedCommands(list)
	if err != nil {
		return "", fmt.Errorf("check a shell command: %w", err)
	}

	return refused(allowed, text, false), nil
}

func refused(list []agents.AllowedCommand, text string, viaXargs bool) string {
	script := func(source string, input bool) bool {
		return refused(list, source, input) == ""
	}

	file, valid := parse(text)
	if !valid {
		return text
	}

	for node := range syntax.Preorder(file) {
		// The parser leaves substitutions in an extended pattern as plain text.
		if glob, ok := node.(*syntax.ExtGlob); ok && strings.ContainsAny(glob.Pattern.Value, "$`") {
			return text
		}

		words := call(node)
		if len(words) != 0 && !domain.Allows(list, words, viaXargs, script) {
			return text[node.Pos().Offset():node.End().Offset()]
		}
	}

	return ""
}

func parse(text string) (*syntax.File, bool) {
	file, err := syntax.NewParser().Parse(strings.NewReader(text), "")

	return file, err == nil && !strings.Contains(text, domain.Unfixed)
}

// Return no words for a node that runs no program itself, such as an assignment.
func call(node syntax.Node) []string {
	switch cmd := node.(type) {
	case *syntax.CallExpr:
		words := make([]string, len(cmd.Args))
		for i, word := range cmd.Args {
			syntax.SplitBraces(word)

			words[i] = value(word.Parts, escaped)
		}

		return words
	case *syntax.DeclClause:
		// With assignments alone, export and its like need no entry.
		if len(cmd.Args) == 0 ||
			slices.ContainsFunc(cmd.Args, func(arg *syntax.Assign) bool { return arg.Naked }) {
			return []string{cmd.Variant.Value, domain.Unfixed}
		}
	case *syntax.LetClause:
		return []string{"let", domain.Unfixed}
	}

	return nil
}

func value(parts []syntax.WordPart, escape *regexp.Regexp) string {
	var word strings.Builder

	for _, part := range parts {
		switch part := part.(type) {
		case *syntax.Lit:
			word.WriteString(escape.ReplaceAllString(part.Value, "$1"))
		case *syntax.SglQuoted:
			word.WriteString(part.Value)

			// $'\x2d' has escapes of its own.
			if part.Dollar {
				word.WriteString(domain.Unfixed)
			}
		case *syntax.DblQuoted:
			word.WriteString(value(part.Parts, quotedEscaped))
		default:
			word.WriteString(domain.Unfixed)
		}
	}

	return word.String()
}

// Log appends to the harness's standard error when it's available.
func Log(line string) {
	file, err := os.OpenFile("/proc/1/fd/2", os.O_WRONLY|os.O_APPEND, 0)
	if err == nil {
		_, _ = file.WriteString(line)
		_ = file.Close()
	}
}
