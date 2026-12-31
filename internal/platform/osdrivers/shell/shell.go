// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package shell writes words for the shell that a person pastes a command into: a POSIX
// shell on Linux and macOS, and PowerShell on Windows. Each system has Word and Program
// in a file of its own.
package shell

import (
	"regexp"
	"strings"
)

// A word that a shell takes as it is. PowerShell reads @ and , as syntax, and takes a
// backslash in a path.
var (
	plainWord           = regexp.MustCompile(`^[A-Za-z0-9_@%+=:,./-]+$`)
	plainPowerShellWord = regexp.MustCompile(`^[A-Za-z0-9_%+=:./\\-]+$`)
)

func posixWord(word string) string {
	if plainWord.MatchString(word) {
		return word
	}

	return "'" + strings.ReplaceAll(word, "'", `'\''`) + "'"
}

// powerShellWord doubles each apostrophe, and each of the curly ones that PowerShell
// reads as an apostrophe.
func powerShellWord(word string) string {
	if plainPowerShellWord.MatchString(word) {
		return word
	}

	doubled := strings.NewReplacer(
		"'", "''", "\u2018", "\u2018\u2018", "\u2019", "\u2019\u2019",
		"\u201a", "\u201a\u201a", "\u201b", "\u201b\u201b",
	)

	return "'" + doubled.Replace(word) + "'"
}

// powerShellProgram puts the call operator before a quoted program, which PowerShell
// would otherwise read as a string.
func powerShellProgram(program string) string {
	word := powerShellWord(program)
	if word != program {
		return "& " + word
	}

	return word
}
