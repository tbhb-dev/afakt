// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package cliprompt reads sensitive values from an interactive terminal.
package cliprompt

import (
	"errors"
	"io"
)

var (
	// ErrInteractiveRequired reports that standard input is not an interactive terminal.
	ErrInteractiveRequired = errors.New("interactive terminal required")
	// ErrCanceled reports that the person canceled the prompt.
	ErrCanceled = errors.New("canceled")
	// ErrTooLong reports that the entered value exceeded the size limit.
	ErrTooLong = errors.New("input too long")
)

// Session reads prompts from an input reader and writes prompts to stderr.
type Session struct {
	in          io.Reader
	stderr      io.Writer
	interactive bool
}

// New returns a Session for the given input, stderr writer, and interactivity flag.
func New(in io.Reader, stderr io.Writer, interactive bool) *Session {
	return &Session{in: in, stderr: stderr, interactive: interactive}
}
