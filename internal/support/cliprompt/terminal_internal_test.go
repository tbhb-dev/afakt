// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package cliprompt

import (
	"context"
	"errors"
	"io"
	"os"
	"testing"
	"time"

	"github.com/creack/pty"

	terminaldriver "go.tbhb.dev/afakt/internal/driver/terminal"
)

// openPipe returns a reader for a pipe, and the end that a person would type into.
func openPipe(t *testing.T) (reader, *os.File) {
	t.Helper()

	input, typed, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _, _ = input.Close(), typed.Close() })

	terminal, err := newReader(int(input.Fd()))
	if err != nil {
		_, ptyErr := pty.GetsizeFull(input)
		if errors.Is(err, errors.ErrUnsupported) || errors.Is(ptyErr, pty.ErrUnsupported) {
			t.Skip(err)
		}

		t.Fatal(err)
	}

	return terminal, typed
}

// TestPipe needs a real pipe and real time, because only the system can show that a
// read ends without input, wakes up for input, and sees the end of it. The virtual
// clock covers the exact times in the other tests. Here, each part of the input
// comes after a read that found none. The deadline ends a trial whose input never
// comes, and Go's own ends a read that never returns.
func TestPipe(t *testing.T) {
	t.Parallel()

	for first, rest := range map[string]string{
		"y" + start + "to": "ken\r" + end + "\r",
		start[:4]:          start[4:] + "token\r" + end + "\r",
	} {
		terminal, typed := openPipe(t)

		deadline, stop := context.WithTimeout(t.Context(), 10*time.Second)
		defer stop()

		ctx, cancel := context.WithCancelCause(deadline)
		next, reads := first, 0
		terminal.read = func(fd int, wait time.Duration, buf []byte) (int, error) {
			// A wait of 100 ms is longer than the quiet time of discard.
			count, err := terminaldriver.Read(fd, min(wait, poll), buf)

			reads++

			if count > 0 {
				cancel(errGone)
			} else if next != "" {
				go func(text string) { _, _ = typed.WriteString(text) }(next)

				next = ""
			}

			return count, err //nolint:wrapcheck // The reader gets what the host returns.
		}

		err := terminal.answer(ctx, func(pressed key) (bool, error) {
			t.Errorf("%q: the prompt got %v", first, pressed)

			return true, nil
		})
		if !errors.Is(err, errGone) || !terminal.decoder.unfinished() {
			t.Fatalf("%q: %v, unfinished %t", first, err, terminal.decoder.unfinished())
		}

		next = rest

		terminal.discard()

		if terminal.decoder.unfinished() {
			t.Errorf("%q: discard didn't wait for the rest", first)
		}

		// About six reads are enough, and a few more after signals.
		if reads > 100 {
			t.Errorf("%q: %d reads, so they don't wait for input", first, reads)
		}

		_ = typed.Close()

		count, err := terminaldriver.Read(terminal.fd, poll, terminal.buf[:])
		if count != 0 || !errors.Is(err, io.EOF) {
			t.Errorf("%q: left %d bytes, then %v", first, count, err)
		}
	}
}

// The input closes before an answer, or in a paste after one.
func TestClosedPipe(t *testing.T) {
	t.Parallel()

	for input, want := range map[string]error{"": io.EOF, "y" + start: nil} {
		terminal, typed := openPipe(t)
		_, _ = typed.WriteString(input)
		_ = typed.Close()
		began := time.Now()

		err := terminal.answer(t.Context(), func(key) (bool, error) { return true, nil })
		terminal.discard()

		if took := time.Since(began); !errors.Is(err, want) || took >= 900*time.Millisecond {
			t.Errorf("%q: took %v: %v", input, took, err)
		}
	}
}

func TestNewReaderRefuses(t *testing.T) {
	t.Parallel()

	for _, fd := range []int{-1, 1 << 20} {
		_, err := newReader(fd)
		if err == nil {
			t.Errorf("got a reader for the file descriptor %d", fd)
		}
	}
}

func TestReadFails(t *testing.T) {
	t.Parallel()

	terminal, _ := openPipe(t)

	// select calls a folder ready, and read refuses it.
	folder, err := os.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = folder.Close() }()

	count, err := terminal.read(int(folder.Fd()), poll, terminal.buf[:])
	if count != 0 || err == nil || errors.Is(err, io.EOF) {
		t.Errorf("read %d bytes of a folder: %v", count, err)
	}
}
