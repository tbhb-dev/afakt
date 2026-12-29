// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package shellguard reads a list and finds commands in Bash source without running it.
package shellguard

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"mvdan.cc/sh/v3/syntax"

	"go.tbhb.dev/afakt/internal/domain/agent"
)

func readList(path string) []agent.CommandRule {
	var entries []map[string]json.RawMessage

	data, err := os.ReadFile(filepath.Clean(path))
	if err != nil || !utf8.Valid(data) || json.Unmarshal(data, &entries) != nil {
		return nil
	}

	rules := make([]agent.CommandRule, len(entries))
	for index, entry := range entries {
		var command string
		if json.Unmarshal(entry["command"], &command) != nil || strings.TrimSpace(command) == "" ||
			strings.ContainsRune(command, 0) {
			return nil
		}

		rules[index].Words = strings.Fields(command)
		if !validOptions(entry, &rules[index]) {
			return nil
		}
	}

	return rules
}

func validOptions(entry map[string]json.RawMessage, rule *agent.CommandRule) bool {
	options := entry["refused_options"]
	delete(entry, "command")
	delete(entry, "refused_options")

	return len(entry) == 0 && (options == nil ||
		json.Unmarshal(options, &rule.RefusedOptions) == nil && rule.RefusedOptions != nil)
}

// Refusal returns the first objection, or an empty string if every call matches.
func Refusal(path, text string) string {
	rules := readList(path)
	if len(rules) == 0 {
		return "The command list is missing, unreadable or empty."
	}

	file, err := syntax.NewParser().Parse(strings.NewReader(text), "")
	if err != nil || strings.ContainsRune(text, 0) || len(file.Stmts) == 0 {
		return "The hook needs a valid Bash command."
	}

	for node := range syntax.Preorder(file) {
		args := arguments(node)
		if len(args) != 0 && !slices.ContainsFunc(rules, func(rule agent.CommandRule) bool {
			return rule.Allows(args)
		}) {
			return "The list does not permit " + text[node.Pos().Offset():node.End().Offset()] + "."
		}
	}

	return ""
}

func arguments(node syntax.Node) []string {
	switch cmd := node.(type) {
	case *syntax.CallExpr:
		args := make([]string, len(cmd.Args))
		for i, word := range cmd.Args {
			args[i] = literal(word.Parts)
		}

		return args
	case *syntax.DeclClause:
		args := []string{cmd.Variant.Value}
		for _, arg := range cmd.Args {
			if arg.Naked && arg.Value != nil {
				args = append(args, literal(arg.Value.Parts))
			}
		}

		return args
	case *syntax.LetClause, *syntax.TimeClause, *syntax.CoprocClause, *syntax.FuncDecl:
		return []string{""}
	default:
		return nil
	}
}

// Keep literal option names even when their values expand. A computed word
// can't match any word of a command prefix.
func literal(parts []syntax.WordPart) string {
	var word strings.Builder

	for _, part := range parts {
		switch value := part.(type) {
		case *syntax.Lit:
			word.WriteString(value.Value)
		case *syntax.SglQuoted:
			word.WriteString(value.Value)
		case *syntax.DblQuoted:
			word.WriteString(literal(value.Parts))
		default:
			word.WriteByte(0)
		}
	}

	return word.String()
}

// Log appends to the workload's standard error when it's available.
func Log(line string) {
	file, err := os.OpenFile("/proc/1/fd/2", os.O_WRONLY|os.O_APPEND, 0)
	if err == nil {
		_, _ = file.WriteString(line)
		_ = file.Close()
	}
}
