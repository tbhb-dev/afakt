// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build unix

package shell

// Word writes word so that the shell reads it back as one word.
func Word(word string) string { return posixWord(word) }

// Program writes the name or path of a program as the first word of a command.
func Program(program string) string { return posixWord(program) }
