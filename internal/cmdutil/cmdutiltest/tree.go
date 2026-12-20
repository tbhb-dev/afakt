// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package cmdutiltest checks conventions shared by command trees.
package cmdutiltest

import (
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"

	"github.com/spf13/cobra"
)

// CheckTree validates command help and sibling names recursively.
func CheckTree(t *testing.T, cmd *cobra.Command) {
	t.Helper()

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
