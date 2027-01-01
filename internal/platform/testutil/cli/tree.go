// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package cli checks conventions shared by command trees.
package cli

import (
	"regexp"
	"slices"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"

	"github.com/spf13/cobra"
)

// CheckTree validates command paths, help and sibling names recursively.
func CheckTree(t *testing.T, cmd *cobra.Command) {
	t.Helper()

	checkPath(cmd, t.Errorf)

	first, _ := utf8.DecodeRuneInString(cmd.Short)
	if strings.TrimSpace(cmd.Use) == "" || !unicode.IsUpper(first) ||
		strings.HasSuffix(strings.TrimSpace(cmd.Short), ".") {
		t.Errorf("%s: invalid Use %q or Short %q", cmd.CommandPath(), cmd.Use, cmd.Short)
	}

	seen := make(map[string]bool)

	for _, child := range cmd.Commands() {
		for _, name := range append([]string{child.Name()}, child.Aliases...) {
			if seen[name] {
				t.Errorf("%s: duplicate command or alias %q", cmd.CommandPath(), name)
			}

			seen[name] = true
		}

		CheckTree(t, child)
	}
}

// go-cli-007 allows one or two nouns followed by a verb. Keep the
// vocabulary explicit so adding a word requires reviewing its role.
const (
	noun = "(agent|auth|config|kb|llm|pr|profile|secret|server|service|token|worker|workload)"
	verb = "(assemble|check|check-command|show|start|healthcheck|create|run|exec|delete|shell|" +
		"list|query|view|logs|stop|size|coverage|enable|disable|export|remove|label|cordon|uncordon|" +
		"join|result)"
)

// helpOnly says whether full is a group that runs only to print its help, so that Cobra
// checks its arguments.
func helpOnly(full string) bool {
	return slices.Contains([]string{
		"af agent", "af workload", "afakt worker token",
		"afakt auth", "afakt auth token",
	}, full)
}

var (
	commandWord = regexp.MustCompile("^[a-z]+(-[a-z]+)*$")
	namespace   = regexp.MustCompile("^" + noun + "( " + noun + ")?$")
	action      = regexp.MustCompile("^" + noun + "( " + noun + ")? " + verb + "$")
)

func checkPath(cmd *cobra.Command, report func(string, ...any)) {
	prefix := strings.TrimSuffix(cmd.CommandPath(), cmd.Name())
	for _, word := range append([]string{cmd.Name()}, cmd.Aliases...) {
		full := prefix + word
		if !commandWord.MatchString(word) {
			report("%s: invalid command word %q", full, word)
		}

		checkShape(full, cmd.HasSubCommands(), cmd.Runnable(), report)
	}
}

func checkShape(full string, hasSubcommands, runnable bool, report func(string, ...any)) {
	// Roots handle help and flags. Both binaries expose build metadata
	// through a standalone version command.
	switch full {
	case "af", "afakt", "afakt-server", "afakt-worker", "afaktup",
		"af version", "afakt version", "afaktup version":
		return
	case "afaktup check", "afaktup install", "afaktup update", "af kb generate-id":
		// go-cli-007 exceptions: afaktup acts on one thing, the installation,
		// and generate-id ends with what it prints.
		return
	case "afakt server", "afakt worker":
		// go-cli-007 exception: installed units and images use these start aliases.
		return
	}

	_, path, _ := strings.Cut(full, " ")
	if hasSubcommands {
		if runnable && !helpOnly(full) {
			// Only these help-only groups validate arguments through RunE.
			report("%s: namespace must not be runnable", full)
		}

		if !namespace.MatchString(path) {
			report("%s: expected one or two nouns", full)
		}

		return
	}

	if !runnable {
		report("%s: leaf command must be runnable", full)
	}

	if !action.MatchString(path) {
		report("%s: expected one or two nouns and a verb", full)
	}
}
