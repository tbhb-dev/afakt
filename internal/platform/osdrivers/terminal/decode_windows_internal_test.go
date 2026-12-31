// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build windows

package terminal

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf16"
	"unicode/utf8"

	"pgregory.net/rapid"
)

var errFake = errors.New("fake console failure")

// event is one of a console. A unit of 0 stands for anything but a key press.
type event struct {
	unit   uint16
	repeat uint16
	at     time.Duration
}

// fake is a console with a clock that only moves while someone waits.
type fake struct {
	events []event
	clock  time.Duration
	// calls counts down, and the call that gets it to 0 fails.
	calls int
}

func (f *fake) fail() error {
	f.calls--
	if f.calls == 0 {
		return errFake
	}

	return nil
}

func (f *fake) now() time.Time { return time.Time{}.Add(f.clock) }

func (f *fake) wait(limit time.Duration) (bool, error) {
	end := f.clock + limit
	if len(f.events) > 0 && f.events[0].at <= end {
		f.clock = max(f.clock, f.events[0].at)

		return true, f.fail()
	}

	f.clock = end

	return false, f.fail()
}

func (f *fake) queued() (uint32, error) {
	var count uint32

	for _, next := range f.events {
		if next.at <= f.clock {
			count++
		}
	}

	return count, f.fail()
}

func (f *fake) peek() (rune, uint16, error) {
	return rune(f.events[0].unit), f.events[0].repeat, f.fail()
}

func (f *fake) drop() error {
	f.events = f.events[1:]

	return f.fail()
}

// drawEvents returns up to 40 events that all come within pairWait.
func drawEvents(draw *rapid.T) []event {
	unit := rapid.OneOf(
		rapid.Just[uint16](0),
		rapid.Uint16Range('a', 'z'),
		rapid.Uint16(),
		rapid.Uint16Range(0xD800, 0xDBFF), // The first half of a character.
		rapid.Uint16Range(0xDC00, 0xDFFF), // The second one.
	)

	repeat := rapid.OneOf(
		rapid.Just[uint16](1),
		rapid.Uint16Range(0, 8),
		rapid.Uint16(),
	)

	var clock time.Duration

	// All of them together come within pairWait, so no half waits in vain.
	return rapid.SliceOfN(rapid.Custom(func(draw *rapid.T) event {
		clock += time.Duration(rapid.IntRange(0, 1).Draw(draw, "gap")) * time.Millisecond

		return event{unit: unit.Draw(draw, "unit"), repeat: repeat.Draw(draw, "repeat"), at: clock}
	}), 0, 40).Draw(draw, "events")
}

// said is the text of the key presses in events: each character as often as the event of
// its first unit says, but at least once and no more than most times.
func said(events []event, most int) string {
	keys := slices.DeleteFunc(slices.Clone(events), func(next event) bool { return next.unit == 0 })

	var text strings.Builder

	for len(keys) > 0 {
		char, times := rune(keys[0].unit), min(max(int(keys[0].repeat), 1), most)
		keys = keys[1:]

		if len(keys) > 0 {
			pair := utf16.DecodeRune(char, rune(keys[0].unit))
			if pair != utf8.RuneError {
				char, keys = pair, keys[1:]
			}
		}

		text.WriteString(strings.Repeat(string(char), times))
	}

	return text.String()
}

// Whatever comes in, the text of all reads is what the keys say, also if a buffer is too
// small for all of it.
func TestDecode(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(draw *rapid.T) {
		events := drawEvents(draw)
		console := &fake{events: events, clock: 0, calls: 0}
		buf := make([]byte, rapid.IntRange(utf8.UTFMax, 64).Draw(draw, "size"))

		var got []byte

		for len(console.events) > 0 {
			left := len(console.events)

			count, err := decode(console, time.Second, buf)
			if err != nil {
				draw.Fatal(err)
			}

			if len(console.events) == left {
				draw.Fatalf(
					"an event of %d never fits into %d bytes",
					console.events[0].repeat,
					len(buf),
				)
			}

			got = append(got, buf[:count]...)
		}

		if want := said(events, len(buf)/utf8.UTFMax); string(got) != want {
			draw.Fatalf("read %q, want %q", got, want)
		}
	})
}

// A failed read says that it read nothing.
func TestDecodeError(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(draw *rapid.T) {
		console := &fake{
			events: drawEvents(draw),
			clock:  0,
			calls:  rapid.IntRange(1, 60).Draw(draw, "calls"),
		}
		buf := make([]byte, 64)

		count, err := decode(console, time.Second, buf)
		if err == nil {
			return
		}

		if count != 0 || !errors.Is(err, errFake) {
			draw.Fatalf("read %d bytes: %v", count, err)
		}
	})
}

func TestDecodeWaits(t *testing.T) {
	t.Parallel()

	const (
		limit = 200 * time.Millisecond
		first = 0xD83D // The halves of 😀.
		last  = 0xDE00
	)

	for name, test := range map[string]struct {
		events []event
		want   string
		takes  time.Duration
	}{
		"nothing comes":           {nil, "", limit},
		"a key comes later":       {[]event{{'a', 1, 150 * time.Millisecond}}, "a", 150 * time.Millisecond},
		"a key is held":           {[]event{{'a', 3, 0}}, "aaa", 0},
		"a count of 0":            {[]event{{'a', 0, 0}}, "a", 0},
		"a count beyond the room": {[]event{{'a', 0xFFFF, 0}}, "aaaaaaaa", 0},
		"no key press":            {[]event{{0, 0, 0}, {'a', 1, 1}}, "", 0},
		"the second half is late": {[]event{{first, 1, 0}, {last, 1, pairWait - 1}}, "😀", pairWait - 1},
		"the halves are held":     {[]event{{first, 2, 0}, {last, 2, 0}}, "😀😀", 0},
		"the second half is gone": {[]event{{'a', 1, 0}, {first, 2, 0}}, "a\uFFFD\uFFFD", pairWait},
		"the wait for it is short": {
			[]event{{first, 1, 0}, {0, 0, pairWait - 1}, {last, 1, pairWait + 1}}, "\uFFFD", pairWait,
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			console := &fake{events: test.events, clock: 0, calls: 0}
			buf := make([]byte, 32)

			count, err := decode(console, limit, buf)
			if string(buf[:count]) != test.want || err != nil || console.clock != test.takes {
				t.Errorf("read %q in %v: %v; want %q in %v",
					buf[:count], console.clock, err, test.want, test.takes)
			}
		})
	}
}

// A read with no time to wait takes what's in the queue, and no more.
func TestDecodeWithoutWait(t *testing.T) {
	t.Parallel()

	const (
		first = 0xD83D // The halves of 😀.
		last  = 0xDE00
	)

	for name, test := range map[string]struct {
		events []event
		want   string
		takes  time.Duration
		left   int
	}{
		"an empty queue":          {nil, "", 0, 0},
		"a key is there":          {[]event{{'y', 1, 0}}, "y", 0, 0},
		"a key comes later":       {[]event{{'y', 1, time.Millisecond}}, "", 0, 1},
		"a key after no press":    {[]event{{0, 0, 0}, {'y', 1, 0}}, "y", 0, 0},
		"both halves are there":   {[]event{{first, 1, 0}, {last, 1, 0}}, "😀", 0, 0},
		"the second half is gone": {[]event{{first, 1, 0}}, "\uFFFD", pairWait, 0},
		"the second half comes":   {[]event{{first, 1, 0}, {last, 1, pairWait - 1}}, "😀", pairWait - 1, 0},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			console := &fake{events: test.events, clock: 0, calls: 0}
			buf := make([]byte, 32)

			count, err := decode(console, 0, buf)
			if string(buf[:count]) != test.want || err != nil || console.clock != test.takes ||
				len(console.events) != test.left {
				t.Errorf("read %q in %v with %d events left: %v; want %q in %v with %d",
					buf[:count], console.clock, len(console.events), err,
					test.want, test.takes, test.left)
			}
		})
	}
}

// Once the time of a first half is over, a second one in the queue stays there.
func TestDecodeHalfOutOfTime(t *testing.T) {
	t.Parallel()

	console := &fake{events: []event{{0xDE00, 1, 0}}, clock: 0, calls: 0}
	text := decoder{from: console, out: make([]byte, 0, 8), first: 0xD83D, times: 1}

	for _, wait := range []time.Duration{0, -time.Millisecond} {
		text.out, text.first = text.out[:0], 0xD83D

		more, err := text.batch(wait)
		if more || err != nil || string(text.out) != "\uFFFD" || len(console.events) != 1 {
			t.Errorf("%v: got %q, %t, %v with %d events left",
				wait, text.out, more, err, len(console.events))
		}
	}
}

func TestMilliseconds(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		limit time.Duration
		want  uint32
	}{
		{-time.Second, 0},
		{500 * time.Microsecond, 1}, // Without rounding up, a short wait would spin.
		{time.Second, 1000},
		{1<<63 - 1, 1<<32 - 2}, // One more would wait forever.
	} {
		if got := milliseconds(test.limit); got != test.want {
			t.Errorf("%v is %d ms, want %d", test.limit, got, test.want)
		}
	}
}
