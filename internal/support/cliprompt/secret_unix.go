// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build darwin || linux

package cliprompt

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"runtime"
	"time"
	"unicode/utf8"

	"golang.org/x/sys/unix"
	"golang.org/x/term"
)

const (
	maxSecretBytes      = 32 << 10
	selectSlice         = 250 * time.Millisecond
	bufSize, maxDrains  = 4096, 64
	kCtrlC, kCtrlD, kBS = 0x03, 0x04, 0x08
	kSpace, kDEL        = 0x20, 0x7f
)

// Tells the errortype analyzer that unix.Errno is compared by value.
var _ error = unix.Errno(0)

// Secret reads a secret without echoing it, joins line breaks, leaves nothing
// of bounded input for the next program, ends at once on Ctrl+C, and returns
// context.Cause(ctx) when ctx ends. Callers should explain in prompt that
// Ctrl+D submits input. No terminal reader can discard future unmarked input
// after returning.
func (s *Session) Secret(ctx context.Context, prompt string) ([]byte, error) {
	file, ok := s.in.(*os.File)
	if !s.interactive || !ok {
		return nil, ErrInteractiveRequired
	}

	termFD := int(file.Fd())
	defer runtime.KeepAlive(file)

	if termFD < 0 || termFD >= unix.FD_SETSIZE || !term.IsTerminal(termFD) {
		return nil, ErrInteractiveRequired
	}

	if ctx.Err() != nil {
		return nil, context.Cause(ctx) //nolint:wrapcheck // Preserve cause.
	}

	oldState, err := term.MakeRaw(termFD)
	if err != nil {
		return nil, fmt.Errorf("enter raw mode: %w", err)
	}

	value, retErr := s.readLoop(ctx, termFD, prompt)

	closeErr := errors.Join(
		drainQueued(termFD), wrapErr("restore terminal", term.Restore(termFD, oldState)),
	)
	if closeErr != nil {
		clear(value)

		return nil, errors.Join(retErr, closeErr)
	}

	return value, retErr
}

func wrapErr(msg string, err error) error {
	if err == nil {
		return nil
	}

	return fmt.Errorf("%s: %w", msg, err)
}

func (s *Session) readLoop(ctx context.Context, termFD int, prompt string) ([]byte, error) {
	_, err := io.WriteString(s.stderr, prompt)
	if err != nil {
		return nil, fmt.Errorf("write prompt: %w", err)
	}

	var parser secretParser

	buf := make([]byte, bufSize)

	for !parser.done {
		chunk, readErr := waitRead(ctx, termFD, buf)
		if readErr != nil {
			clear(parser.buf)

			return nil, readErr
		}

		for _, val := range chunk {
			if parser.done {
				break
			}

			parser.step(val)
		}

		clear(chunk)
	}

	if parser.err != nil {
		clear(parser.buf)

		return nil, parser.err
	}

	return parser.buf, nil
}

func drainQueued(termFD int) error {
	buf := make([]byte, bufSize)

	for range maxDrains {
		ready, err := selectFD(termFD, 0)
		if err != nil || !ready {
			return err
		}

		_, err = unix.Read(termFD, buf)
		if err != nil && !errors.Is(err, unix.EINTR) {
			return wrapErr("flush input", err)
		}
	}

	return nil
}

func waitRead(ctx context.Context, termFD int, buf []byte) ([]byte, error) {
	if ctx.Err() != nil {
		return nil, context.Cause(ctx) //nolint:wrapcheck // Preserve cause.
	}

	ready, err := selectFD(termFD, selectSlice)
	if err != nil || !ready {
		return nil, err
	}

	if ctx.Err() != nil {
		return nil, context.Cause(ctx) //nolint:wrapcheck // Preserve cause.
	}

	return readOnce(termFD, buf)
}

func selectFD(termFD int, wait time.Duration) (bool, error) {
	deadline := time.Now().Add(wait)

	for {
		var fds unix.FdSet

		fds.Set(termFD)

		timeout := unix.NsecToTimeval(max(0, time.Until(deadline).Nanoseconds()))

		count, err := unix.Select(termFD+1, &fds, nil, nil, &timeout)
		if errors.Is(err, unix.EINTR) {
			if wait > 0 && time.Now().Before(deadline) {
				continue
			}

			return false, nil
		}

		return count > 0 && fds.IsSet(termFD), wrapErr("wait for input", err)
	}
}

func readOnce(termFD int, buf []byte) ([]byte, error) {
	for {
		count, err := unix.Read(termFD, buf)
		if errors.Is(err, unix.EINTR) {
			continue
		}

		if err != nil {
			return nil, fmt.Errorf("read secret: %w", err)
		}

		if count == 0 {
			return nil, fmt.Errorf("read secret: %w", io.EOF)
		}

		return buf[:count], nil
	}
}

type secretParser struct {
	buf           []byte
	discard, done bool
	err           error
}

func (p *secretParser) step(val byte) {
	switch val {
	case kCtrlC:
		p.fail(ErrCanceled)
	case kCtrlD:
		p.finish()
	case kDEL, kBS:
		if !p.discard && len(p.buf) > 0 {
			_, size := utf8.DecodeLastRune(p.buf)
			p.buf = p.buf[:len(p.buf)-size]
		}
	default:
		if val >= kSpace && !p.discard {
			if len(p.buf) >= maxSecretBytes {
				clear(p.buf)
				p.buf, p.discard = nil, true
			} else {
				p.buf = append(p.buf, val)
			}
		}
	}
}

func (p *secretParser) finish() {
	switch {
	case p.discard:
		p.fail(ErrTooLong)
	case len(p.buf) == 0:
		p.fail(ErrCanceled)
	default:
		p.done = true
	}
}

func (p *secretParser) fail(err error) {
	clear(p.buf)
	p.buf, p.discard, p.done, p.err = nil, true, true, err
}
