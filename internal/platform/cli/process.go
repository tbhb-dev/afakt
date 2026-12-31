// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package cli

import (
	"io"
	"os"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/shell"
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

// ShellWord writes word so that the system's shell reads it back as one word, for a
// command that a person pastes. That's a POSIX shell on Linux and macOS, and PowerShell
// on Windows.
func ShellWord(word string) string { return shell.Word(word) }

// ShellProgram writes the name or path of a program as the first word of such a command.
// PowerShell reads a quoted word there as a string, so the call operator goes before it.
func ShellProgram(program string) string { return shell.Program(program) }
