// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package cli

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	escape = 0x1b
	// maxColor is the longest parameter list of a sequence that can still be a color.
	maxColor = 64
)

// TerminalText writes text from outside, such as a workload's output, to a terminal. It
// spells out each control character, control sequence and character that turns the
// direction of text, so the terminal shows it and doesn't act on it. Line breaks, tabs
// and colors stay. The text can arrive in pieces of any size.
type TerminalText struct {
	out  io.Writer
	held []byte // The end of the text so far, which the next piece can complete.
}

// NewTerminalText returns a writer to out, which is a terminal. Call Flush after the
// last piece.
func NewTerminalText(out io.Writer) *TerminalText {
	return &TerminalText{out: out, held: nil}
}

// Write shows piece, and holds back an end that can't be judged yet.
func (t *TerminalText) Write(piece []byte) (int, error) {
	err := t.show(append(t.held, piece...), false)
	if err != nil {
		return 0, err
	}

	return len(piece), nil
}

// Flush shows what Write held back.
func (t *TerminalText) Flush() error { return t.show(t.held, true) }

func (t *TerminalText) show(text []byte, last bool) error {
	var shown []byte

	done := 0

	for done < len(text) {
		next, size := showFirst(text[done:], last)
		if size == 0 {
			break
		}

		shown = append(shown, next...)
		done += size
	}

	t.held = append(t.held[:0], text[done:]...)

	if len(shown) == 0 {
		return nil
	}

	_, err := t.out.Write(shown)

	return errors.Join(err)
}

// showFirst returns what a terminal gets for the start of text, and how many bytes of
// text that stands for. It returns no bytes if more text can change the answer.
func showFirst(text []byte, last bool) ([]byte, int) {
	switch first := text[0]; {
	case first == '\n' || first == '\t' || first >= ' ' && first < 0x7f:
		return text[:1], 1
	case first == '\r':
		return showReturn(text, last)
	case first == escape:
		size, known := colorSize(text)

		switch {
		case size > 0:
			return text[:size], size
		case !known && !last:
			return nil, 0
		}

		return spelled(escape), 1
	}

	if !last && !utf8.FullRune(text) {
		return nil, 0
	}

	char, size := utf8.DecodeRune(text)

	switch {
	case char == utf8.RuneError && size == 1:
		return fmt.Appendf(nil, `\x%02x`, text[0]), 1
	case unicode.IsControl(char) || unicode.Is(unicode.Bidi_Control, char):
		return spelled(char), size
	}

	return text[:size], size
}

// showReturn keeps a carriage return that ends a line. One on its own goes back to the
// start of the line, where what follows would cover the text.
func showReturn(text []byte, last bool) ([]byte, int) {
	switch {
	case len(text) > 1 && text[1] == '\n':
		return text[:2], 2
	case len(text) == 1 && !last:
		return nil, 0
	}

	return spelled('\r'), 1
}

// spelled writes out a character that a terminal would obey.
func spelled(char rune) []byte {
	return []byte(strings.Trim(strconv.QuoteRuneToASCII(char), "'"))
}

// colorSize returns the length of the color sequence at the start of text, which starts
// with an escape, or zero if there's none. It isn't known yet if more text can make one.
func colorSize(text []byte) (int, bool) {
	const start = len("\x1b[")

	if len(text) < start {
		return 0, false
	}

	if text[1] != '[' {
		return 0, true
	}

	end := start
	for end < len(text) && end-start <= maxColor && strings.IndexByte("0123456789;:", text[end]) >= 0 {
		end++
	}

	switch {
	case end-start > maxColor:
		return 0, true
	case end == len(text):
		return 0, false
	case text[end] != 'm' || !isColor(string(text[start:end])):
		return 0, true
	}

	return end + 1, true
}

// isColor reports whether the parameters of a style sequence only set colors and weights
// that leave the text on the screen. Hidden or blinking text, for one, doesn't count.
func isColor(params string) bool {
	fields := strings.Split(params, ";")

	for at := 0; at < len(fields); at++ {
		head, _, joined := strings.Cut(fields[at], ":")

		code, err := strconv.Atoi(cmp.Or(head, "0"))

		switch {
		case err != nil:
			return false
		case code == 38 || code == 48:
			// The color is in this field, after colons, or in the next ones.
			if joined {
				continue
			}

			at += colorFields(fields[at+1:])
			if at >= len(fields) || fields[at] == "" {
				return false
			}
		case joined && code != 4 || !isStyle(code):
			return false
		}
	}

	return true
}

// colorFields returns how many fields after 38 or 48 name the color: 5 and a number of
// the palette, or 2 and three parts. It returns more than there are for anything else.
func colorFields(rest []string) int {
	const palette, parts = 2, 4

	switch {
	case len(rest) >= palette && rest[0] == "5":
		return palette
	case len(rest) >= parts && rest[0] == "2":
		return parts
	}

	return len(rest) + 1
}

func isStyle(code int) bool {
	switch {
	case code >= 0 && code <= 4, code == 7, code >= 22 && code <= 24, code == 27:
		return true // Reset, bold, faint, italic, underline and reverse, and their ends.
	case code >= 30 && code <= 37, code == 39, code >= 90 && code <= 97:
		return true // The text's color.
	case code >= 40 && code <= 47, code == 49, code >= 100 && code <= 107:
		return true // The background's color.
	}

	return false
}
