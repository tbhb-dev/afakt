// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package shellword writes the words of a command that a person pastes into the
// system's shell: a POSIX shell on Linux and macOS, and PowerShell on Windows. It's apart
// from package cli, which also goes into programs that print no such command and name
// what they link.
package shellword

import "go.tbhb.dev/afakt/internal/platform/osdrivers/shell"

// Quote writes word so that the shell reads it back as one word.
func Quote(word string) string { return shell.Word(word) }

// Program writes the name or path of a program as the first word of such a command.
// PowerShell reads a quoted word there as a string, so the call operator goes before it.
func Program(program string) string { return shell.Program(program) }
