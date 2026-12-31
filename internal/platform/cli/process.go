// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package cli

import (
	"io"
	"os"
	"regexp"
	"runtime"
	"strings"
)

// Process is what a program gets from the system that runs it. A program's main passes
// [Current] to its run function, and a test builds one of its own.
type Process struct {
	Args      []string // without the program's name
	Stdin     io.Reader
	Stdout    io.Writer
	Stderr    io.Writer
	LookupEnv func(string) (string, bool)
	Version   string
	Program   string //exhaustruct:optional // the name that started it, such as afakt-next
}

// Current returns the running process of a program with this version.
func Current(version string) Process {
	return Process{
		Args:      os.Args[1:],
		Stdin:     os.Stdin,
		Stdout:    os.Stdout,
		Stderr:    os.Stderr,
		LookupEnv: os.LookupEnv,
		Version:   version,
		Program:   os.Args[0],
	}
}

// Getenv returns a variable of the environment, and nothing if it isn't set.
func (p Process) Getenv(key string) string {
	value, _ := p.LookupEnv(key)

	return value
}

// A word that a shell takes as it is. PowerShell reads @ and , as syntax, and takes a
// backslash in a path.
var (
	plainWord           = regexp.MustCompile(`^[A-Za-z0-9_@%+=:,./-]+$`)
	plainPowerShellWord = regexp.MustCompile(`^[A-Za-z0-9_%+=:./\\-]+$`)
)

// ShellWord writes word so that the system's shell reads it back as one word, for a
// command that a person pastes. That's a POSIX shell on Linux and macOS, and PowerShell
// on Windows.
func ShellWord(word string) string { return shellWord(runtime.GOOS, word) }

// ShellProgram writes the name or path of a program as the first word of such a command.
// PowerShell reads a quoted word there as a string, so the call operator goes before it.
func ShellProgram(program string) string { return shellProgram(runtime.GOOS, program) }

// shellProgram is ShellProgram for the system with this name.
func shellProgram(system, program string) string {
	word := shellWord(system, program)
	if system == "windows" && word != program {
		return "& " + word
	}

	return word
}

// shellWord is ShellWord for the system with this name.
func shellWord(system, word string) string {
	if system == "windows" {
		return powerShellWord(word)
	}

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
