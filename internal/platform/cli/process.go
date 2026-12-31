// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package cli

import (
	"io"
	"os"
	"regexp"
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

// plainWord is a word that a shell takes as it is.
var plainWord = regexp.MustCompile(`^[A-Za-z0-9_@%+=:,./-]+$`)

// ShellWord writes word so that a POSIX shell reads it back as one word, for a command
// that a person pastes.
func ShellWord(word string) string {
	if plainWord.MatchString(word) {
		return word
	}

	return "'" + strings.ReplaceAll(word, "'", `'\''`) + "'"
}
