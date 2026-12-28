// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build windows

package terminal

import (
	"bytes"
	"errors"
	"testing"
	"time"
	"unicode/utf16"
	"unicode/utf8"

	"pgregory.net/rapid"
)

var errFake = errors.New("fake console failure")

// event is one of a console. A unit of 0 stands for anything but a key press.
type event struct {
	unit uint16
	at   time.Duration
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

func (f *fake) peek() (rune, error) { return rune(f.events[0].unit), f.fail() }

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

	var clock time.Duration

	// All of them together come within pairWait, so no half waits in vain.
	return rapid.SliceOfN(rapid.Custom(func(draw *rapid.T) event {
		clock += time.Duration(rapid.IntRange(0, 1).Draw(draw, "gap")) * time.Millisecond

		return event{unit: unit.Draw(draw, "unit"), at: clock}
	}), 0, 40).Draw(draw, "events")
}

// Whatever comes in, the text of all reads is what the keys say, also if a buffer is too
// small for all of it.
func TestDecode(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(draw *rapid.T) {
		events := drawEvents(draw)

		var units []uint16

		for _, next := range events {
			if next.unit != 0 {
				units = append(units, next.unit)
			}
		}

		console := &fake{events: events, clock: 0, calls: 0}
		buf := make([]byte, rapid.IntRange(utf8.UTFMax, 24).Draw(draw, "size"))

		var got []byte

		for len(console.events) > 0 {
			count, err := decode(console, time.Second, buf)
			if err != nil {
				draw.Fatal(err)
			}

			got = append(got, buf[:count]...)
		}

		if want := string(utf16.Decode(units)); string(got) != want {
			draw.Fatalf("read %q, want %q", got, want)
		}
	})
}

// What someone types can be a secret.
func TestDecodeErrorLeavesNothing(t *testing.T) {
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

		if count != 0 || !errors.Is(err, errFake) || !bytes.Equal(buf, make([]byte, len(buf))) {
			draw.Fatalf("read %d bytes and left %q: %v", count, buf, err)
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
		"nothing comes":            {nil, "", limit},
		"a key comes later":        {[]event{{'a', 150 * time.Millisecond}}, "a", 150 * time.Millisecond},
		"no key press":             {[]event{{0, 0}, {'a', 1}}, "", 0},
		"the second half is late":  {[]event{{first, 0}, {last, pairWait - 1}}, "😀", pairWait - 1},
		"the second half is gone":  {[]event{{'a', 0}, {first, 0}}, "a\uFFFD", pairWait},
		"the wait for it is short": {[]event{{first, 0}, {0, pairWait - 1}, {last, pairWait + 1}}, "\uFFFD", pairWait},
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
