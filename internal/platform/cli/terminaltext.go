// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package cli

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	terminaldriver "go.tbhb.dev/afakt/internal/platform/osdrivers/terminal"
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
	// restore ends what made the terminal act on the colors.
	restore func() error
}

// NewTerminalText returns a writer to out, which is a terminal. Call Flush after the
// last piece.
func NewTerminalText(out io.Writer) *TerminalText {
	text := &TerminalText{out: out, held: nil, restore: func() error { return nil }}

	if file, ok := out.(*os.File); ok {
		// A terminal that can't be changed still gets the text, with its colors as text.
		text.restore, _ = terminaldriver.ObeyEscapes(int(file.Fd()))
	}

	return text
}

// Write shows piece, and holds back an end that can't be judged yet.
func (t *TerminalText) Write(piece []byte) (int, error) {
	err := t.show(append(t.held, piece...), false)
	if err != nil {
		return 0, err
	}

	return len(piece), nil
}

// Flush shows what Write held back, and puts the terminal back as it was.
func (t *TerminalText) Flush() error { return errors.Join(t.show(t.held, true), t.restore()) }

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
		return showEscape(text, last)
	}

	return showRune(text, last)
}

// showRune is showFirst for a character that's neither printable ASCII nor handled alone.
func showRune(text []byte, last bool) ([]byte, int) {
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

// showEscape keeps a whole color sequence. Any other escape is spelled out, and what
// follows it then shows as text.
func showEscape(text []byte, last bool) ([]byte, int) {
	size, known := colorSize(text)

	switch {
	case size > 0:
		return text[:size], size
	case !known && !last:
		return nil, 0
	}

	return spelled(escape), 1
}

// showReturn keeps a carriage return that ends a line. One on its own goes back to the
// start of the line, where what follows would cover the text.
func showReturn(text []byte, last bool) ([]byte, int) {
	switch {
	case len(text) > 1 && text[1] == '\n':
		return text[:len("\r\n")], len("\r\n")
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

// isColor reports whether the parameters of a style sequence only set and end colors.
// Bold, underline and every other style don't count.
func isColor(params string) bool {
	fields := strings.Split(params, ";")

	for len(fields) > 0 {
		used := colorFields(fields)
		if used == 0 {
			return false
		}

		fields = fields[used:]
	}

	return true
}

// colorFields returns how many fields the parameter at the start of fields takes, or
// zero if it isn't allowed.
func colorFields(fields []string) int {
	const foreground, background = 38, 48

	head, _, joined := strings.Cut(fields[0], ":")

	code, err := strconv.Atoi(cmp.Or(head, "0"))

	switch {
	case err != nil:
		return 0
	case code == foreground || code == background:
		if joined {
			return 1 // The color is in this field, after colons.
		}

		return namedColor(fields[1:])
	case joined || !isColorCode(code):
		return 0
	}

	return 1
}

// namedColor is colorFields for 38 or 48 whose color is in the next fields: 5 and a number
// of the palette, or 2 and three parts.
func namedColor(rest []string) int {
	const palette, parts = 2, 4

	used := 0

	switch {
	case len(rest) >= palette && rest[0] == "5" && rest[1] != "":
		used = palette
	case len(rest) >= parts && rest[0] == "2":
		used = parts
	}

	// A part after a colon can be a style of its own, such as 4:3.
	if used == 0 || strings.Contains(strings.Join(rest[:used], ";"), ":") {
		return 0
	}

	return 1 + used
}

// isColorCode allows the reset, which ends a color, and the colors of the text and of the
// background.
func isColorCode(code int) bool {
	allowed := [][2]int{{0, 0}, {30, 37}, {39, 47}, {49, 49}, {90, 97}, {100, 107}}

	return slices.ContainsFunc(allowed, func(codes [2]int) bool {
		return code >= codes[0] && code <= codes[1]
	})
}
