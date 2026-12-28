// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package cliprompt

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

var errGone = errors.New("server gone")

// typing returns a read function for a terminal where each part of the input comes
// after a pause. Its reads also end early without input, as after a signal.
func typing(pause time.Duration, parts ...string) func(int, time.Duration, []byte) (int, error) {
	next := time.Now().Add(pause)

	return func(_ int, wait time.Duration, buf []byte) (int, error) {
		time.Sleep(min(wait, 10*time.Millisecond))

		if len(parts) == 0 || time.Now().Before(next) {
			return 0, nil
		}

		count := copy(buf, parts[0])
		parts, next = parts[1:], next.Add(pause)

		return count, nil
	}
}

// TestAnswer types q to end the prompt, and x for a callback that fails.
func TestAnswer(t *testing.T) {
	t.Parallel()

	for _, trial := range []struct {
		input, keys string
		want        error
		unfinished  bool
	}{
		{"a\x1b[Aq", "'a' 'q' ", nil, false},
		{"q\x03b" + start + "c", "'q' ", nil, true},
		{"xb", "'x' ", errGone, false},
		{start + "a\x03b", "in:'a' ", ErrCanceled, true},
		{start + "a\x03b" + end + "c", "in:'a' ", ErrCanceled, false},
	} {
		synctest.Test(t, func(t *testing.T) {
			var (
				terminal reader
				keys     string
			)

			terminal.read = typing(0, trial.input)

			err := terminal.answer(t.Context(), func(pressed key) (bool, error) {
				keys += fmt.Sprint(pressed, " ")

				if pressed.char == 'x' {
					return true, errGone
				}

				return pressed.char == 'q', nil
			})
			if !errors.Is(err, trial.want) || keys != trial.keys ||
				terminal.decoder.unfinished() != trial.unfinished {
				t.Errorf("%q: %s, unfinished %t: %v",
					trial.input, keys, terminal.decoder.unfinished(), err)
			}

			if terminal.buf != [4096]byte{} {
				t.Errorf("%q: the buffer still holds input", trial.input)
			}
		})
	}
}

// The context ends between a read and its first key.
func TestContextEndsAfterRead(t *testing.T) {
	t.Parallel()

	for first, rest := range map[string]string{
		"y" + start + "to": "ken\r" + end + "\r",
		start[:4]:          start[4:] + "token\r" + end + "\r",
	} {
		synctest.Test(t, func(t *testing.T) {
			ctx, cancel := context.WithCancelCause(t.Context())

			var terminal reader

			terminal.read = func(_ int, _ time.Duration, buf []byte) (int, error) {
				defer cancel(errGone)

				return copy(buf, first), nil
			}

			err := terminal.answer(ctx, func(pressed key) (bool, error) {
				t.Errorf("%q: the prompt got %v", first, pressed)

				return true, nil
			})
			if !errors.Is(err, errGone) || !terminal.decoder.unfinished() {
				t.Fatalf("%q: %v, unfinished %t", first, err, terminal.decoder.unfinished())
			}

			// The rest of the paste comes long after the quiet time.
			terminal.read = typing(400*time.Millisecond, rest)
			began := time.Now()

			terminal.discard()

			took := time.Since(began)
			if took != 400*time.Millisecond+quiet || terminal.decoder.unfinished() {
				t.Errorf("%q: took %v, unfinished %t", first, took, terminal.decoder.unfinished())
			}
		})
	}
}

func TestDiscardTimes(t *testing.T) {
	t.Parallel()

	for _, trial := range []struct {
		before, input string // The input comes in bytes, 40 ms apart.
		want          time.Duration
	}{
		{"", "", quiet},
		{"", "abc", 120*time.Millisecond + quiet},
		{start, end, 240*time.Millisecond + quiet},
		{start, "", time.Second},
		{"\x1b[20", "", time.Second},
		{"", strings.Repeat("a", 30), time.Second},
	} {
		synctest.Test(t, func(t *testing.T) {
			var terminal reader

			feed(&terminal.decoder, trial.before)
			terminal.read = typing(40*time.Millisecond, strings.Split(trial.input, "")...)
			began := time.Now()

			terminal.discard()

			if took := time.Since(began); took != trial.want {
				t.Errorf("%q, then %q: %v, want %v", trial.before, trial.input, took, trial.want)
			}

			if terminal.buf != [4096]byte{} {
				t.Errorf("%q: the buffer still holds input", trial.input)
			}
		})
	}
}

func TestReadStops(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		var terminal reader

		feed(&terminal.decoder, start)
		terminal.read = func(int, time.Duration, []byte) (int, error) { return 0, io.EOF }
		began := time.Now()

		err := terminal.answer(t.Context(), nil)
		terminal.discard()

		if took := time.Since(began); !errors.Is(err, io.EOF) || took != 0 {
			t.Errorf("after the end of the input: %v, %v", took, err)
		}

		ctx, cancel := context.WithTimeoutCause(t.Context(), 250*time.Millisecond, errGone)
		defer cancel()

		terminal.read = func(_ int, wait time.Duration, _ []byte) (int, error) {
			time.Sleep(wait)

			return 0, nil
		}

		err = terminal.answer(ctx, nil)
		if took := time.Since(began); !errors.Is(err, errGone) || took != 300*time.Millisecond {
			t.Errorf("after the end of the context: %v, %v", took, err)
		}
	})
}
