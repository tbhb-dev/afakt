// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package cliprompt

import (
	"context"
	"errors"
	"io"
	"os"
	"testing"
	"testing/synctest"
	"time"
)

var errGone = errors.New("server gone")

// The rest of a paste comes through a real pipe, because readFor has to wait for
// it in the system, as it does at a terminal. TestDiscardTimes checks the times.
func TestContextEndsAfterRead(t *testing.T) {
	t.Parallel()

	for first, rest := range map[string]string{
		"y" + start + "to": "ken\r" + end + "\r",
		start[:4]:          start[4:] + "token\r" + end + "\r",
	} {
		t.Run(first, func(t *testing.T) {
			t.Parallel()

			input, out, err := os.Pipe()
			if err != nil {
				t.Fatal(err)
			}

			t.Cleanup(func() { _ = errors.Join(input.Close(), out.Close()) })

			ctx, cancel := context.WithCancelCause(t.Context())

			var terminal reader

			terminal.fd = int(input.Fd())
			terminal.read = func(fd int, wait time.Duration, buf []byte) (int, error) {
				defer cancel(errGone)

				return readFor(fd, wait, buf)
			}

			if !usable(terminal.fd) {
				t.Skip("this system has no reader")
			}

			_, _ = out.WriteString(first)

			err = terminal.answer(ctx, func(pressed key) (bool, error) {
				t.Errorf("the prompt got %v", pressed)

				return true, nil
			})
			if !errors.Is(err, errGone) || !terminal.decoder.unfinished() {
				t.Fatalf("got %v, unfinished %t", err, terminal.decoder.unfinished())
			}

			// A slow paste pauses for longer than the quiet time.
			time.AfterFunc(400*time.Millisecond, func() {
				_, _ = out.WriteString(rest)
				_ = out.Close()
			})

			terminal.discard()

			// The next program finds the end of the input, and nothing before it.
			left, err := readFor(terminal.fd, 10*time.Second, terminal.buf[:])
			if left != 0 || !errors.Is(err, io.EOF) || terminal.decoder.unfinished() {
				t.Errorf("left %q: %v", terminal.buf[:left], err)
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
		{"", "", 50 * time.Millisecond},
		{"", "abc", 170 * time.Millisecond},
		{start, end, 290 * time.Millisecond},
		{start, "", time.Second},
		{"", "every 40 ms, for 1.2 s in all.", time.Second},
	} {
		synctest.Test(t, func(t *testing.T) {
			var terminal reader

			began, input := time.Now(), trial.input
			terminal.read = func(_ int, wait time.Duration, buf []byte) (int, error) {
				// It ends early without input too, as after a signal.
				time.Sleep(min(wait, 10*time.Millisecond))

				if time.Since(began)%(40*time.Millisecond) != 0 {
					return 0, nil
				}

				count := copy(buf[:1], input)
				input = input[count:]

				return count, nil
			}

			feed(&terminal.decoder, trial.before)
			terminal.discard()

			if took := time.Since(began); took != trial.want {
				t.Errorf("%q, then %q: %v, want %v", trial.before, trial.input, took, trial.want)
			}
		})
	}
}

func TestAnswerNoticesEnd(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithTimeoutCause(t.Context(), 250*time.Millisecond, errGone)
		defer cancel()

		var terminal reader

		terminal.read = func(_ int, wait time.Duration, _ []byte) (int, error) {
			time.Sleep(wait)

			return 0, nil
		}

		began := time.Now()

		err, took := terminal.answer(ctx, nil), time.Since(began)
		if !errors.Is(err, errGone) || took != 300*time.Millisecond {
			t.Errorf("answer took %v: %v", took, err)
		}
	})
}
