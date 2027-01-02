// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package authfailure supplies diagnostics shared by af authentication commands.
package authfailure

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"go.tbhb.dev/afakt/internal/platform/cli"
)

type hintedError struct {
	error

	command string
}

func (e *hintedError) Unwrap() error { return e.error }
func (e *hintedError) Hint() string  { return e.command }

// Hinted returns a coded error whose JSON hint names the next command to run.
func Hinted(code, message, hint string) error {
	err := cli.NewCodeError(code, message)
	if hint == "" {
		return err
	}

	return &hintedError{error: err, command: hint}
}

// BrokenSignIn reports a damaged record without including anything from it.
func BrokenSignIn(program string) error {
	command := program + " auth login"

	return Hinted("broken-sign-in", "Run "+command+" again.", command)
}

// CleanText makes text from outside safe for a terminal without doubling
// backslashes in Windows paths. Control, format, and unprintable characters
// are spelled out.
func CleanText(text string) string {
	var out strings.Builder

	for index := 0; index < len(text); {
		char, size := utf8.DecodeRuneInString(text[index:])
		if char == utf8.RuneError && size == 1 {
			fmt.Fprintf(&out, `\x%02x`, text[index])
			index++

			continue
		}

		if unicode.IsPrint(char) {
			out.WriteRune(char)
		} else {
			quoted := strconv.QuoteRuneToASCII(char)
			out.WriteString(quoted[1 : len(quoted)-1])
		}

		index += size
	}

	return out.String()
}
