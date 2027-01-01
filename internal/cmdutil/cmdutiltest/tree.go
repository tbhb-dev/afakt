// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package cmdutiltest checks conventions shared by command trees.
package cmdutiltest

import (
	"regexp"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"

	"github.com/spf13/cobra"
)

// CheckTree validates command paths, help and sibling names recursively.
func CheckTree(t *testing.T, cmd *cobra.Command) {
	t.Helper()

	checkCommand(cmd, t.Errorf)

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
	noun = "(agent|config|kb|llm|pr|profile|server|service|token|worker|workload)"
	verb = "(assemble|check|check-command|show|start|healthcheck|create|run|exec|delete|shell|" +
		"list|query|view|size|coverage|enable|disable|export|remove|label|cordon|uncordon|" +
		"join)"
)

var (
	commandWord = regexp.MustCompile("^[a-z]+(-[a-z]+)*$")
	namespace   = regexp.MustCompile("^" + noun + "( " + noun + ")?$")
	action      = regexp.MustCompile("^" + noun + "( " + noun + ")? " + verb + "$")
)

// checkCommand checks the path and help of one command, without its children.
func checkCommand(cmd *cobra.Command, report func(string, ...any)) {
	checkPath(cmd, report)

	first, _ := utf8.DecodeRuneInString(cmd.Short)
	if strings.TrimSpace(cmd.Use) == "" || !unicode.IsUpper(first) ||
		strings.HasSuffix(strings.TrimSpace(cmd.Short), ".") {
		report("%s: invalid Use %q or Short %q", cmd.CommandPath(), cmd.Use, cmd.Short)
	}
}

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
	case "afaktup check", "afaktup install", "afaktup update", "af kb generate-id",
		"afakt-watchdog":
		// go-cli-007 exceptions: afaktup acts on one thing, the installation,
		// generate-id ends with what it prints, and afakt-watchdog does one
		// check and has no other command.
		return
	case "afakt server", "afakt worker":
		// go-cli-007 exception: installed units and images use these start aliases.
		return
	}

	_, path, _ := strings.Cut(full, " ")
	if hasSubcommands {
		if runnable && full != "afakt workload" {
			// Only the help-only workload group validates arguments through RunE.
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
