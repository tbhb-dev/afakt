// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package cliprompt

const (
	ctrlC  = 0x03
	escape = 0x1b
	bits   = 8 // The size of a byte.

	// The parameters of the marks around a paste, ESC [200~ and ESC [201~.
	pasteStart = '2'<<16 | '0'<<8 | '0'
	pasteEnd   = '2'<<16 | '0'<<8 | '1'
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
	inPaste bool
	pasted  bool
}

// next takes one byte, and reports whether it's a key. A control byte is one in
// every state, so that Ctrl+C and Enter work after a stray Esc.
func (d *decoder) next(char byte) (key, bool) {
	pressed := key{char: char, inPaste: d.inPaste, pasted: d.pasted}

	switch {
	case char == escape:
		d.state = escaped

		return pressed, false
	case char < ' ':
		d.state = text
	case d.state != text:
		d.sequence(char)

		return pressed, false
	}

	return pressed, true
}

// sequence takes a byte of an escape sequence.
func (d *decoder) sequence(char byte) {
	switch d.state {
	case escaped:
		d.state, d.last = introduced(char), 0
	case parameters:
		if char < '@' || char > '~' {
			d.last = d.last<<bits | uint32(char)

			return
		}

		d.state = text

		if char == '~' {
			d.mark()
		}
	case single:
		d.state = text
	case text, reply:
	}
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
