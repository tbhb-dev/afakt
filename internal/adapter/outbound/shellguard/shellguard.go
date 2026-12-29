// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package shellguard finds the calls in Bash source without running it.
package shellguard

import (
	"fmt"
	"os"
	"regexp"
	"strings"

	"mvdan.cc/sh/v3/syntax"

	"go.tbhb.dev/afakt/internal/domain/agent"
)

var (
	escaped       = regexp.MustCompile(`(?s)\\(.)`)
	quotedEscaped = regexp.MustCompile("\\\\([$`\"\\\\])")
)

// Refused returns the first call that the JSON list doesn't allow, the whole text
// if it isn't Bash, or an empty string. It fails without a valid list.
func Refused(list, text string) (string, error) {
	allowed, err := agent.ParseAllowedCommands(list)
	if err != nil {
		return "", fmt.Errorf("check a shell command: %w", err)
	}

	file, valid := parse(text)
	if !valid {
		return text, nil
	}

	for node := range syntax.Preorder(file) {
		words := call(node)
		if len(words) != 0 && !agent.Allows(allowed, words) {
			return text[node.Pos().Offset():node.End().Offset()], nil
		}
	}

	return "", nil
}

func parse(text string) (*syntax.File, bool) {
	file, err := syntax.NewParser().Parse(strings.NewReader(text), "")

	return file, err == nil && !strings.Contains(text, agent.Unfixed)
}

// Return no words for a node that runs no program itself, such as an assignment.
func call(node syntax.Node) []string {
	switch cmd := node.(type) {
	case *syntax.CallExpr:
		words := make([]string, len(cmd.Args))
		for i, word := range cmd.Args {
			words[i] = value(word)
		}

		return words
	case *syntax.DeclClause:
		return declaration(cmd)
	case *syntax.LetClause:
		return []string{"let", agent.Unfixed}
	default:
		return nil
	}
}

// An assignment can't be an option, so only the other words count. With
// assignments alone, export and its like need no entry.
func declaration(cmd *syntax.DeclClause) []string {
	words := []string{cmd.Variant.Value}

	for _, arg := range cmd.Args {
		switch {
		case arg.Naked && arg.Value != nil:
			words = append(words, value(arg.Value))
		case arg.Naked:
			words = append(words, arg.Name.Value)
		}
	}

	if len(words) == 1 && len(cmd.Args) != 0 {
		return nil
	}

	return words
}

func value(word *syntax.Word) string {
	// SplitBraces changes the word, and the walk still needs the original.
	split := *word
	if syntax.SplitBraces(&split) {
		return agent.Unfixed
	}

	return join(word.Parts, escaped)
}

func join(parts []syntax.WordPart, escape *regexp.Regexp) string {
	var word strings.Builder

	for _, part := range parts {
		switch part := part.(type) {
		case *syntax.Lit:
			word.WriteString(escape.ReplaceAllString(part.Value, "$1"))
		case *syntax.SglQuoted:
			word.WriteString(part.Value)

			// $'\x2d' has escapes of its own.
			if part.Dollar {
				word.WriteString(agent.Unfixed)
			}
		case *syntax.DblQuoted:
			word.WriteString(join(part.Parts, quotedEscaped))
		default:
			word.WriteString(agent.Unfixed)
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
