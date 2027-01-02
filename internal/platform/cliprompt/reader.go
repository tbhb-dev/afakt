// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package cliprompt asks a person questions at a terminal. It reads what they type
// or paste in raw mode, and keeps everything else that arrives until the end off the
// screen and away from the program that reads next.
package cliprompt

import (
	"context"
	"errors"
	"time"

	terminaldriver "go.tbhb.dev/afakt/internal/platform/osdrivers/terminal"
)

// ErrCanceled reports that the person pressed Ctrl+C, or Ctrl+D without
// an answer.
var ErrCanceled = errors.New("canceled")

const (
	poll  = 100 * time.Millisecond // How long the end of a context can go unnoticed.
	quiet = 300 * time.Millisecond // How long discard waits for more input.
	limit = time.Second            // How long discard takes at most.
)

// handler takes one key. It reports whether the prompt is done, as it is after an
// error.
type handler func(key) (bool, error)

// reader reads the keys of one prompt.
type reader struct {
	fd int
	// read waits for input at fd for a limited time and reads once. It returns 0
	// bytes when none came or a signal arrived, and no bytes with an error.
	read    func(fd int, wait time.Duration, buf []byte) (int, error)
	decoder decoder
	buf     [4096]byte
}

// newReader returns a reader for the terminal fd, or an error if this host can't
// wait for its input. Call it before the prompt changes the terminal.
func newReader(fd int) (reader, error) {
	var terminal reader

	terminal.fd, terminal.read = fd, terminaldriver.Read

	return terminal, terminaldriver.Check(fd)
}

// answer gives handle one key at a time until the prompt is done. Ctrl+C ends it
// with [ErrCanceled], also inside a paste, and the end of ctx ends it with the
// cause. Call it again, or discard, for the input after that.
func (r *reader) answer(ctx context.Context, handle handler) error {
	for {
		if ctx.Err() != nil {
			return context.Cause(ctx) //nolint:wrapcheck // The caller compares it.
		}

		count, err := r.read(r.fd, poll, r.buf[:])
		if err != nil {
			return err
		}

		done, err := r.decode(ctx, r.buf[:count], handle)
		if done {
			return err
		}
	}
}

// decode passes all of chunk through the decoder, also after the prompt is done.
// Otherwise discard would miss a paste that starts in the same chunk.
func (r *reader) decode(ctx context.Context, chunk []byte, handle handler) (bool, error) {
	done, err := false, error(nil)

	for _, char := range chunk {
		pressed, ok := r.decoder.next(char)

		switch {
		case !ok || done:
		case ctx.Err() != nil:
			done, err = true, context.Cause(ctx)
		case pressed.char == ctrlC:
			done, err = true, ErrCanceled
		default:
			done, err = handle(pressed)
		}
	}

	return done, err
}

// drop takes the input that's there already, so that none of it answers a question. It
// keeps the state of a paste or an escape sequence, and stops after 1 s in any case.
func (r *reader) drop() {
	for start := time.Now(); time.Since(start) < limit; {
		count, err := r.read(r.fd, 0, r.buf[:])
		if err != nil || count == 0 {
			return
		}

		for _, char := range r.buf[:count] {
			r.decoder.next(char)
		}
	}
}

// discard drops the input that is left after a prompt. It stops once no input
// came for 300 ms and no paste or escape sequence is open, or on a read error, and
// after 1 s in any case.
//
// Input that arrives later goes to the next program, also the rest of a marked
// paste. Its start mark is gone by then, so a shell runs each line of that rest
// that ends in a line break.
func (r *reader) discard() {
	start, last := time.Now(), time.Now()

	for {
		// A read of 0 bytes can also be a signal, so only the clock tells.
		wait := limit - time.Since(start)
		if !r.decoder.unfinished() {
			wait = min(wait, quiet-time.Since(last))
		}

		if wait <= 0 {
			return
		}

		count, err := r.read(r.fd, wait, r.buf[:])
		if err != nil {
			return
		}

		for _, char := range r.buf[:count] {
			r.decoder.next(char)

			last = time.Now()
		}
	}
}
