// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package cliprompt

import "unicode"

const (
	ctrlC  = 0x03
	escape = 0x1b
	bits   = 8 // The size of a byte.

	// The parameters of the marks around a paste, ESC [200~ and ESC [201~.
	pasteStart = '2'<<16 | '0'<<8 | '0'
	pasteEnd   = '2'<<16 | '0'<<8 | '1'

	fields       = 3       // How many fields and sub-fields numbers keeps.
	tooLarge     = 1 << 24 // More than any code point or set of modifiers.
	otherKey     = 27      // The first number of xterm's form.
	ctrl         = 4       // The bit of the Ctrl key.
	allModifiers = 255     // The bits of all modifiers.
	release      = 3       // The event of a key that goes up.
)

// key is one byte that a person typed or pasted.
type key struct {
	char    byte
	inPaste bool // It's inside a marked paste that is still open.
	pasted  bool // A whole marked paste came before it.
}

type state uint8

const (
	text       state = iota
	escaped          // After ESC.
	parameters       // After ESC [, up to the final byte.
	single           // After ESC O, which one byte ends.
	reply            // In a terminal's reply, up to a control byte.
)

// decoder turns the bytes of a terminal into keys and drops escape sequences.
// It keeps its state between reads, because a mark can arrive in parts. Its size
// is fixed, however long a sequence gets.
type decoder struct {
	state   state
	last    uint32 // The last four bytes of the parameters.
	numbers numbers
	inPaste bool
	pasted  bool
}

// next takes one byte, and reports whether it's a key. A control byte is one in
// every state, so that Ctrl+C and Enter work after a stray Esc. Ctrl+C and Ctrl+D
// in the form of an escape sequence give their control byte.
func (d *decoder) next(char byte) (key, bool) {
	pressed := key{char: char, inPaste: d.inPaste, pasted: d.pasted}

	switch {
	case char == escape:
		d.state = escaped

		return pressed, false
	case char < ' ':
		d.state = text
	case d.state != text:
		pressed.char = d.sequence(char)

		return pressed, pressed.char != 0
	}

	return pressed, true
}

// sequence takes a byte of an escape sequence. It returns the control byte of the
// key that the sequence stands for, or 0.
func (d *decoder) sequence(char byte) byte {
	switch d.state {
	case escaped:
		var none numbers

		d.state, d.last, d.numbers = introduced(char), 0, none
	case parameters:
		if char < '@' || char > '~' {
			d.last = d.last<<bits | uint32(char)
			d.numbers.add(char)

			return 0
		}

		d.state = text

		if char == '~' {
			d.mark()
		}

		return d.numbers.key(char)
	case single:
		d.state = text
	case text, reply:
	}

	return 0
}

// numbers holds the first parameters of an escape sequence. Semicolons separate
// its fields, and colons the sub-fields.
type numbers struct {
	values     [fields][fields]uint32
	field, sub uint8 // Where the next digit goes, or fields if nowhere.
	other      bool  // There was something else than a number or a separator.
}

func (n *numbers) add(char byte) {
	switch {
	case char == ';':
		n.field, n.sub = min(n.field+1, fields), 0
	case char == ':':
		n.sub = min(n.sub+1, fields)
	case char < '0' || char > '9':
		n.other = true
	case n.field < fields && n.sub < fields:
		value := &n.values[n.field][n.sub]
		*value = min(*value*10+uint32(char-'0'), tooLarge)
	}
}

// key returns the control byte of Ctrl+C or Ctrl+D, or 0 for anything else. Other
// modifiers don't matter, and a repeated key counts like a pressed one. A
// terminal sends one of these. In the first, everything after the code can be
// missing, and more fields can follow:
//
//	ESC [ code:shifted:base ; modifiers:event ; text ; serial u
//	ESC [ 27 ; modifiers ; code ~
//
// See https://sw.kovidgoyal.net/kitty/keyboard-protocol/ for the first, and
// modifyOtherKeys in https://invisible-island.net/xterm/ctlseqs/ctlseqs.html for
// the second. xterm can send its keys in the first form, too.
func (n *numbers) key(final byte) byte {
	modifiers, event := max(n.values[1][0], 1)-1, n.values[1][1]
	if n.other || modifiers&ctrl == 0 || modifiers > allModifiers || event >= release {
		return 0
	}

	switch n.code(final) {
	case 'c', 'C': // xterm sends the capital with Shift or Caps Lock.
		return ctrlC
	case 'd', 'D':
		return ctrlD
	}

	return 0
}

// code returns the character of the key, or 0 if the sequence has neither form.
func (n *numbers) code(final byte) uint32 {
	code := n.values[0][0]

	switch {
	case final == 'u' && code > unicode.MaxASCII:
		return n.values[0][2] // The key at the same place of a Latin keyboard.
	case final == 'u':
		return code
	case final == '~' && code == otherKey && n.field == 2:
		return n.values[2][0]
	}

	return 0
}

// introduced returns the state after ESC and char.
func introduced(char byte) state {
	switch char {
	case '[':
		return parameters
	case 'O':
		return single
	case ']', 'P', '_', '^', 'X':
		return reply
	}

	return text
}

func (d *decoder) mark() {
	switch d.last {
	case pasteStart:
		d.inPaste = true
	case pasteEnd:
		d.pasted = d.pasted || d.inPaste
		d.inPaste = false
	}
}

// unfinished reports whether a paste or an escape sequence is still open.
func (d *decoder) unfinished() bool { return d.inPaste || d.state != text }
