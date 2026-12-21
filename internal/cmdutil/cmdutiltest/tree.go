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

	checkPath(t, cmd)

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
	noun = "(server|worker)"
	verb = "(start|healthcheck)"
)

var (
	commandWord = regexp.MustCompile("^[a-z]+(-[a-z]+)*$")
	namespace   = regexp.MustCompile("^" + noun + "( " + noun + ")?$")
	action      = regexp.MustCompile("^" + noun + "( " + noun + ")? " + verb + "$")
)

func checkPath(t *testing.T, cmd *cobra.Command) {
	t.Helper()

	for _, word := range append([]string{cmd.Name()}, cmd.Aliases...) {
		if !commandWord.MatchString(word) {
			t.Errorf("%s: invalid command word %q", cmd.CommandPath(), word)
		}
	}

	// Roots handle help and flags. Both binaries expose build metadata
	// through a standalone version command.
	switch cmd.CommandPath() {
	case "af", "afakt", "af version", "afakt version":
		return
	case "afakt server", "afakt worker":
		// go-cli-007 exception: installed units and images use these start aliases.
		return
	}

	_, path, _ := strings.Cut(cmd.CommandPath(), " ")
	if cmd.Runnable() {
		if !action.MatchString(path) {
			t.Errorf("%s: expected one or two nouns and a verb", cmd.CommandPath())
		}
	} else if !namespace.MatchString(path) {
		t.Errorf("%s: expected one or two nouns", cmd.CommandPath())
	}
}
