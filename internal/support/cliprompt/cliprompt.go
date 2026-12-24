// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package cliprompt

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"runtime"
	"sync"

	"golang.org/x/term"
)

// ErrInteractiveRequired reports that there's no terminal to ask at, or that the
// caller doesn't allow questions.
var ErrInteractiveRequired = errors.New("interactive terminal required")

const (
	ctrlD = 0x04

	// These tell the terminal to put marks around a paste, and to stop that. Raw
	// mode needs the carriage return to get back to the left edge.
	marksOn  = "\x1b[?2004h"
	marksOff = "\x1b[?2004l\r\n"

	cutOff = "The paste was cut off. If the rest of it shows up here, delete it and don't press Enter.\r\n" +
		"Your shell runs any line of it that ends in a line break.\r\n"
)

// Session asks a person questions at a terminal.
type Session struct {
	in          io.Reader
	stderr      io.Writer
	interactive bool
}

// New returns a session that reads from in and writes to stderr. Its questions
// return [ErrInteractiveRequired] unless both are terminals and interactive is
// true.
//
// After a question ends, the session discards input until 50 ms have passed
// without input and no paste or escape sequence is unfinished. It stops after one
// second even if input is still arriving, or sooner on a read error. Later input
// can reach the next program and appear on the screen. A shell can run a line
// that already ends in a line break without another Enter. An unfinished paste or
// escape sequence produces a warning on stderr. Late unmarked input can arrive
// without a warning.
func New(in io.Reader, stderr io.Writer, interactive bool) *Session {
	return &Session{in: in, stderr: stderr, interactive: interactive}
}

// Confirm asks a yes-or-no question. Enter takes the default, and a paste never
// answers. Ctrl+C and Ctrl+D return [ErrCanceled], and the end of ctx returns its
// cause. The answer is false on any error.
func (s *Session) Confirm(ctx context.Context, question string, defaultYes bool) (bool, error) {
	choice, enter := " [y/N] ", "n"
	if defaultYes {
		choice, enter = " [Y/n] ", "y"
	}

	var answer string

	err := s.run(ctx, question+choice, func(pressed key) (bool, error) {
		var err error

		answer, err = confirm(pressed, enter)
		if answer == "" {
			return err != nil, err
		}

		_, err = io.WriteString(s.stderr, answer)

		return true, err //nolint:wrapcheck // It says which file it couldn't write.
	})

	return err == nil && answer == "y", err
}

// confirm returns the answer that a key gives, y or n, or "" if it gives none.
// The Enter key gives the answer in enter.
func confirm(pressed key, enter string) (string, error) {
	if pressed.inPaste {
		return "", nil
	}

	switch pressed.char {
	case ctrlD:
		return "", ErrCanceled
	case 'y', 'Y':
		return "y", nil
	case 'n', 'N':
		return "n", nil
	case '\r', '\n':
		return enter, nil
	}

	return "", nil
}

// open returns a reader for the session's terminal.
func (s *Session) open() (reader, error) {
	input, isFile := s.in.(*os.File)
	output, isOutputFile := s.stderr.(*os.File)

	if !s.interactive || !isFile || !isOutputFile ||
		!term.IsTerminal(int(input.Fd())) || !term.IsTerminal(int(output.Fd())) {
		return reader{}, ErrInteractiveRequired
	}

	terminal, err := newReader(int(input.Fd()))
	if err != nil {
		return reader{}, fmt.Errorf("%w: %w", ErrInteractiveRequired, err)
	}

	return terminal, nil
}

// run shows prompt and gives handle one key at a time until the prompt is done.
// It then discards the input that is left and restores the terminal.
func (s *Session) run(ctx context.Context, prompt string, handle handler) error {
	terminal, err := s.open()
	if err != nil {
		return err
	}

	if ctx.Err() != nil {
		return context.Cause(ctx) //nolint:wrapcheck // The caller compares it.
	}

	// The code below has only the descriptor, and a file that Go collects closes it.
	defer runtime.KeepAlive(s.in)

	before, err := term.MakeRaw(terminal.fd)
	if err != nil {
		return fmt.Errorf("prepare the terminal: %w", err)
	}

	restore := sync.OnceValue(func() error {
		text := marksOff
		if terminal.decoder.unfinished() {
			text += cutOff
		}

		_, writeErr := io.WriteString(s.stderr, text)

		return errors.Join(writeErr, term.Restore(terminal.fd, before))
	})
	defer func() { _ = restore() }() // For a panic.

	_, err = io.WriteString(s.stderr, marksOn+prompt)
	if err == nil {
		err = terminal.answer(ctx, handle)
	}

	terminal.discard()

	return errors.Join(err, restore())
}
