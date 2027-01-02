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

	"golang.org/x/term"

	terminaldriver "go.tbhb.dev/afakt/internal/platform/osdrivers/terminal"
)

// ErrInteractiveRequired reports that there's no terminal to ask at.
var ErrInteractiveRequired = errors.New("interactive terminal required")

const (
	ctrlD = 0x04

	// These tell the terminal to put marks around a paste, and to stop that.
	marksOn  = "\x1b[?2004h"
	marksOff = "\x1b[?2004l"

	cutOff = "The paste was cut off. If the rest of it shows up here, delete it and don't press Enter.\n" +
		"Your shell runs any line of it that ends in a line break.\n"
)

// Session asks a person questions at a terminal. From its first question until Close,
// the terminal shows nothing that they type or paste, and the session drops whatever
// answers no question.
type Session struct {
	in        io.Reader
	stderr    io.Writer
	interrupt func()
	restore   func() error // It's nil while the terminal is as before.
	// unescape ends what made the output act on escape codes. It comes after the last
	// code, which is after restore.
	unescape func() error
	// pause ends the reading between questions, after which nothing reads the
	// terminal. It reports whether a paste or an escape sequence is unfinished.
	pause func() bool
}

// New returns a session that reads from in and writes to stderr. Its questions
// return [ErrInteractiveRequired] unless both are terminals. Ctrl+C outside a
// question calls interrupt, because the terminal sends no signal for it then.
func New(in io.Reader, stderr io.Writer, interrupt func()) *Session {
	none := func() error { return nil }

	return &Session{in, stderr, interrupt, nil, none, func() bool { return false }}
}

// Close puts the terminal back as it was before the first question. Defer it where the
// program ends, so that it also runs after a panic, and so that no output comes later.
//
// It first drops input until 300 ms have passed without any and no paste or escape
// sequence is unfinished, for at most one second. Later input can reach the next
// program and appear on the screen. A shell can run a line that already ends in a line
// break without another Enter. An unfinished paste or escape sequence produces a
// warning on stderr. Late unmarked input can arrive without a warning.
//
// It returns no error: a terminal that it can't restore is gone.
func (s *Session) Close() {
	if s.restore == nil {
		return
	}

	// The code below has only the descriptors, and a file that Go collects closes its own.
	defer runtime.KeepAlive(s)

	text := marksOff
	if s.pause() {
		text += cutOff
	}

	_ = s.restore()
	s.restore = nil
	_, _ = io.WriteString(s.stderr, text)
	_ = s.unescape()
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

	err := s.run(ctx, question+choice, false, func(pressed key) (bool, error) {
		var err error

		answer, err = confirm(pressed, enter)
		if answer == "" {
			return err != nil, err
		}

		_, err = io.WriteString(s.stderr, answer)

		return true, err
	})

	return err == nil && answer == "y", err
}

// Agree asks a question that only y or Y answers with yes, for one that a wrong key
// mustn't approve. Any other key is no, and a paste never answers. What arrived before the
// question shows never answers either. Ctrl+C and Ctrl+D return [ErrCanceled], and the
// end of ctx returns its cause. The answer is false on any error.
func (s *Session) Agree(ctx context.Context, question string) (bool, error) {
	yes := false

	err := s.run(ctx, question+" [y/N] ", true, func(pressed key) (bool, error) {
		if pressed.inPaste {
			return false, nil
		}

		if pressed.char == ctrlD {
			return true, ErrCanceled
		}

		answer := "n"
		if pressed.char == 'y' || pressed.char == 'Y' {
			yes, answer = true, "y"
		}

		_, err := io.WriteString(s.stderr, answer)

		return true, err
	})

	return err == nil && yes, err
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

// open returns a reader for the session's terminal, and the descriptor of its output.
func (s *Session) open() (reader, int, error) {
	input, isFile := s.in.(*os.File)
	output, isOutputFile := s.stderr.(*os.File)

	if !isFile || !isOutputFile ||
		!term.IsTerminal(int(input.Fd())) || !term.IsTerminal(int(output.Fd())) {
		return reader{}, 0, ErrInteractiveRequired
	}

	terminal, err := newReader(int(input.Fd()))
	if err != nil {
		return reader{}, 0, fmt.Errorf("%w: %w", ErrInteractiveRequired, err)
	}

	return terminal, int(output.Fd()), nil
}

// run shows prompt and gives handle one key at a time until the prompt is done. With
// fresh, what was typed before the prompt shows is dropped.
func (s *Session) run(ctx context.Context, prompt string, fresh bool, handle handler) error {
	terminal, output, err := s.open()
	if err != nil {
		return err
	}

	if ctx.Err() != nil {
		return context.Cause(ctx) //nolint:wrapcheck // The caller compares it.
	}

	err = s.hide(terminal.fd, output)
	if err != nil {
		return err
	}

	defer s.ignore(ctx, &terminal) // Also after a panic.

	if fresh {
		terminal.drop()
	}

	_, err = io.WriteString(s.stderr, prompt)
	if err == nil {
		err = terminal.answer(ctx, handle)
	}

	_, writeErr := io.WriteString(s.stderr, "\n")

	return errors.Join(err, writeErr)
}

// hide changes the terminal for the first question. For a later one, it ends what
// ignore started.
func (s *Session) hide(terminal, output int) error {
	if s.restore != nil {
		s.pause()

		return nil
	}

	before, err := term.MakeRaw(terminal)
	if err == nil {
		s.restore = func() error { return term.Restore(terminal, before) }
		err = terminaldriver.KeepLines(terminal)
	}

	if err == nil {
		s.unescape, err = terminaldriver.ObeyEscapes(output)
	}

	if err != nil {
		return fmt.Errorf("prepare the terminal: %w", err)
	}

	_, err = io.WriteString(s.stderr, marksOn)

	return err
}

// ignore drops all input until pause.
func (s *Session) ignore(ctx context.Context, terminal *reader) {
	ctx, stop := context.WithCancel(context.WithoutCancel(ctx))
	unfinished := make(chan bool, 1)
	s.pause = func() bool {
		stop()

		return <-unfinished
	}

	go func() {
		none := func(key) (bool, error) { return false, nil }
		for errors.Is(terminal.answer(ctx, none), ErrCanceled) {
			s.interrupt()
		}

		terminal.discard()

		unfinished <- terminal.decoder.unfinished()
	}()
}
