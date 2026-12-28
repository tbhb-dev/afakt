// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package terminal

import (
	"time"
	"unicode/utf16"
	"unicode/utf8"
)

// Windows splits some characters into two halves, each in an event of its own.
// pairWait is how long the first half waits for the second one.
const pairWait = 50 * time.Millisecond

// secondHalf is the lowest of the second halves.
const secondHalf = 0xDC00

// queue has the events of a console, oldest first.
type queue interface {
	now() time.Time
	// wait returns false if no event came within limit.
	wait(limit time.Duration) (bool, error)
	queued() (uint32, error)
	// peek returns the UTF-16 unit of the first event, or 0 if it isn't a key press. The
	// event stays until drop.
	peek() (rune, error)
	drop() error
}

// decoder turns events into UTF-8.
type decoder struct {
	from queue
	out  []byte // Never grows beyond its capacity.
	// first is the first half of a character, or 0, and waits until deadline.
	first    rune
	deadline time.Time
}

// decode does what [Read] says.
func decode(from queue, wait time.Duration, buf []byte) (int, error) {
	if len(buf) < utf8.UTFMax {
		return 0, errConsole
	}

	var text decoder

	text.from, text.out = from, buf[:0:len(buf)]

	more, err := text.batch(wait)
	for more && err == nil {
		more, err = text.batch(text.deadline.Sub(from.now()))
	}

	if err != nil {
		clear(text.out) // It can hold a secret.

		return 0, err
	}

	return len(text.out), nil
}

// batch waits for events and takes all that are there. It returns true if half of a
// character is left, which needs another batch.
func (d *decoder) batch(wait time.Duration) (bool, error) {
	ready := wait > 0
	if ready {
		var err error

		ready, err = d.from.wait(wait)
		if err != nil {
			return false, err
		}
	}

	if !ready {
		if d.first != 0 {
			d.out = utf8.AppendRune(d.out, utf8.RuneError)
		}

		return false, nil
	}

	count, err := d.from.queued()
	if err != nil {
		return false, err
	}

	for range count {
		unit, err := d.from.peek()
		if err != nil {
			return false, err
		}

		if !d.take(unit) {
			return false, nil
		}

		err = d.from.drop()
		if err != nil {
			return false, err
		}
	}

	return d.first != 0, nil
}

// take adds unit to the text. It returns false if there's no room for it.
func (d *decoder) take(unit rune) bool {
	if unit == 0 {
		return true
	}

	if d.first != 0 {
		// Without the second half, this is [utf8.RuneError], and unit is still to come.
		char := utf16.DecodeRune(d.first, unit)
		d.out, d.first = utf8.AppendRune(d.out, char), 0

		if char != utf8.RuneError {
			return true
		}
	}

	if cap(d.out)-len(d.out) < utf8.UTFMax {
		return false
	}

	if utf16.IsSurrogate(unit) && utf16.DecodeRune(unit, secondHalf) != utf8.RuneError {
		d.first, d.deadline = unit, d.from.now().Add(pairWait)
	} else {
		d.out = utf8.AppendRune(d.out, unit)
	}

	return true
}
