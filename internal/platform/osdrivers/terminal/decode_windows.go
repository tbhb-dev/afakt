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
	// peek returns the UTF-16 unit of the first event, or 0 if it isn't a key press or a
	// release of Alt, and its repeat count. The event stays until drop.
	peek() (rune, uint16, error)
	drop() error
}

// decoder turns events into UTF-8.
type decoder struct {
	from queue
	out  []byte // Never grows beyond its capacity.
	// first is the first half of a character, or 0, and waits until deadline.
	first    rune
	deadline time.Time
	// times is how often the character of the last key comes. Its first half decides.
	times int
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
		return 0, err
	}

	return len(text.out), nil
}

// batch waits for events and takes all that are there, also with no time to wait. It
// returns true if half of a character is left, which needs another batch.
func (d *decoder) batch(wait time.Duration) (bool, error) {
	// A first half whose time is over gets no second one, also not one from the queue.
	ready := wait > 0 || d.first == 0
	if ready {
		var err error

		ready, err = d.from.wait(max(wait, 0))
		if err != nil {
			return false, err
		}
	}

	if !ready {
		if d.first != 0 {
			d.add(utf8.RuneError)
		}

		return false, nil
	}

	count, err := d.from.queued()
	if err != nil {
		return false, err
	}

	for range count {
		unit, repeat, err := d.from.peek()
		if err != nil {
			return false, err
		}

		if !d.take(unit, repeat) {
			return false, nil
		}

		err = d.from.drop()
		if err != nil {
			return false, err
		}
	}

	return d.first != 0, nil
}

// add appends char to the text, times times.
func (d *decoder) add(char rune) {
	for range d.times {
		d.out = utf8.AppendRune(d.out, char)
	}
}

// take adds unit to the text, repeat times. A count of 0 is 1, and an empty buffer has
// room for every count that's taken. It returns false if the text has no room for all of
// them, and then it takes none.
func (d *decoder) take(unit rune, repeat uint16) bool {
	if unit == 0 {
		return true
	}

	if d.first != 0 {
		// Without the second half, this is [utf8.RuneError], and unit is still to come.
		char := utf16.DecodeRune(d.first, unit)
		d.add(char)
		d.first = 0

		if char != utf8.RuneError {
			return true
		}
	}

	// The limit keeps an event from waiting forever for room.
	times := min(max(int(repeat), 1), cap(d.out)/utf8.UTFMax)
	if cap(d.out)-len(d.out) < times*utf8.UTFMax {
		return false
	}

	d.times = times

	if utf16.IsSurrogate(unit) && utf16.DecodeRune(unit, secondHalf) != utf8.RuneError {
		d.first, d.deadline = unit, d.from.now().Add(pairWait)
	} else {
		d.add(unit)
	}

	return true
}
