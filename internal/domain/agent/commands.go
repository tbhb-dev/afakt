// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package agent

import (
	"slices"
	"strings"
)

// CommandRule permits one prefix of a command's argument vector.
type CommandRule struct {
	Words, RefusedOptions []string
}

// Allows tests options only after the required words and before the first --.
func (r CommandRule) Allows(args []string) bool {
	n := len(r.Words)
	if n > len(args) || !slices.Equal(r.Words, args[:n]) {
		return false
	}

	for _, arg := range args[n:] {
		if arg == "--" {
			break
		}

		if slices.ContainsFunc(r.RefusedOptions, func(option string) bool {
			return matchesOption(arg, option)
		}) {
			return false
		}
	}

	return true
}

func matchesOption(arg, option string) bool {
	name, _, _ := strings.Cut(strings.ReplaceAll(arg, "\\", ""), "=")
	if name == option {
		return true
	}

	const short = 2

	return len(option) == short && strings.HasPrefix(name, "-") &&
		!strings.HasPrefix(name, "--") && strings.Contains(name, option[1:])
}
