// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package cliprompt

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"unicode/utf8"
)

// ErrTooLong reports that the input has more than 32 KiB.
var ErrTooLong = errors.New("input too long")

const (
	backspace = 0x08
	del       = 0x7f // What most terminals send for Backspace.
	maxSecret = 32 << 10
	mask      = "[hidden input]"
)

// SecretValue holds what a person typed or pasted at a hidden prompt. fmt, slog and
// JSON show a mask in its place, so convert it to a byte slice to use its bytes.
//
// fmt calls no method of a private field. So a struct that has the value in one still
// prints the bytes. Don't keep it there.
type SecretValue []byte

// Format writes the mask for every verb of fmt. Without it, a verb such as %d
// prints the bytes.
func (SecretValue) Format(state fmt.State, _ rune) { _, _ = io.WriteString(state, mask) }

// String returns the mask.
func (SecretValue) String() string { return mask }

// GoString returns the mask.
func (SecretValue) GoString() string { return mask }

// LogValue returns the mask.
func (SecretValue) LogValue() slog.Value { return slog.StringValue(mask) }

// MarshalText returns the mask.
func (SecretValue) MarshalText() ([]byte, error) { return []byte(mask), nil }

// Secret shows prompt as it is, and returns what the person types or pastes, up to
// 32 KiB. It shows nothing of the input, and drops line breaks and other control
// characters, so a wrapped token is one value. The caller owns the value, and has
// to clear it after use.
//
// Ctrl+D ends the input. A Ctrl+D character inside a paste that the terminal put marks
// around is dropped. Enter ends the input only after such a paste, because without marks
// it can be a line break of the paste. So the prompt should name Ctrl+D.
//
// Ctrl+C, and Ctrl+D without any text, return [ErrCanceled]. Longer input returns
// [ErrTooLong], and the end of ctx returns its cause. The value is nil on any error.
//
// The limits in the comment of [New] apply here too: the rest of a token that
// arrives too late goes to the shell and shows on the screen.
func (s *Session) Secret(ctx context.Context, prompt string) (SecretValue, error) {
	typed := newEntry()

	return typed.result(s.run(ctx, prompt, typed.take))
}

// entry collects the text of a secret. Its value never moves in memory, so that no
// copy is left behind.
type entry struct {
	value   SecretValue
	tooLong bool
}

func newEntry() *entry { return &entry{value: make(SecretValue, 0, maxSecret), tooLong: false} }

// take is the handler of the prompt.
func (e *entry) take(pressed key) (bool, error) {
	char := pressed.char

	switch {
	case char == ctrlD && !pressed.inPaste, ends(pressed):
		return true, e.check()
	case !pressed.inPaste && (char == backspace || char == del):
		e.erase()
	case char >= ' ' && char != del:
		e.add(char)
	}

	return false, nil
}

// ends reports whether a key is Enter after a marked paste.
func ends(pressed key) bool {
	return pressed.pasted && !pressed.inPaste && (pressed.char == '\r' || pressed.char == '\n')
}

func (e *entry) add(char byte) {
	if len(e.value) == cap(e.value) {
		e.tooLong = true

		return
	}

	e.value = append(e.value, char)
}

// erase removes the last character, which can have several bytes.
func (e *entry) erase() {
	_, size := utf8.DecodeLastRune(e.value)
	kept := len(e.value) - size

	clear(e.value[kept:])

	e.value = e.value[:kept]
}

// check returns the error for a finished input that isn't a secret.
func (e *entry) check() error {
	switch {
	case e.tooLong:
		return ErrTooLong
	case len(e.value) == 0:
		return ErrCanceled
	}

	return nil
}

// result returns the value itself, or after an error of the prompt, clears all of
// its memory.
func (e *entry) result(err error) (SecretValue, error) {
	if err != nil {
		clear(e.value[:cap(e.value)])

		return nil, err
	}

	return e.value, nil
}
