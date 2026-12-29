// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package runtime

import (
	"bytes"
	"context"
	"fmt"
	"strconv"
	"sync"
)

// bundleInput is a checkout's task as the host's streams see it. It passes the
// bundle on to the script that reads it, and only as many bytes as announced.
type bundleInput struct {
	script *running // reads the bundle
	stop   context.CancelCauseFunc
	ended  chan struct{} // closes once nothing of the checkout runs, and code is set
	code   *int          // nil after a cancel

	mu       sync.Mutex // guards the fields below
	left     int        // bytes of the bundle still to come
	complete bool       // all of them came, and then the end of the input
	unread   bool       // nothing reads the input anymore
}

// Write passes on a part of the bundle. More than announced ends the checkout.
func (b *bundleInput) Write(data []byte) (int, error) {
	b.mu.Lock()

	long := len(data) > b.left
	if !long {
		b.left -= len(data)
	}

	b.mu.Unlock()

	if long {
		b.stop(errLong)

		return 0, errLong
	}

	count, err := b.script.Write(data)
	if err != nil {
		b.drop() // The script has ended, or closed its input.
	}

	return count, err
}

// CloseWrite ends the script's input, but only after the whole bundle: with a
// part of it, the script never sees an end.
func (b *bundleInput) CloseWrite() error {
	b.mu.Lock()
	b.complete = b.left == 0
	complete := b.complete
	b.mu.Unlock()

	if !complete {
		b.stop(errShort)

		return nil
	}

	return b.script.CloseWrite()
}

// InputEnded ends the checkout if the stream of its input ends too early.
func (b *bundleInput) InputEnded() {
	b.mu.Lock()
	lost := !b.complete && !b.unread
	b.mu.Unlock()

	if lost {
		b.stop(errShort)
	}
}

// ExitCode returns once nothing of the checkout runs, or with ctx's error.
func (b *bundleInput) ExitCode(ctx context.Context) (*int, error) {
	select {
	case <-b.ended:
		return b.code, nil
	case <-ctx.Done():
		return nil, fmt.Errorf("wait for the checkout: %w", ctx.Err())
	}
}

// Resize does nothing: a checkout has no terminal.
func (*bundleInput) Resize(context.Context, uint32, uint32) error { return nil }

// drop notes that nothing reads the input anymore, so that the end of its stream
// says nothing about the bundle.
func (b *bundleInput) drop() {
	b.mu.Lock()
	defer b.mu.Unlock()

	b.unread = true
}

// whole reports whether the script got the whole bundle and its end.
func (b *bundleInput) whole() bool {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.complete
}

// diagnostics keeps the end of what a checkout printed.
type diagnostics struct {
	mu   sync.Mutex
	last []byte
}

// Write keeps the newest bytes.
func (d *diagnostics) Write(data []byte) (int, error) {
	d.mu.Lock()
	defer d.mu.Unlock()

	d.last = append(d.last, data...)
	d.last = d.last[max(0, len(d.last)-maxDiagnostics):]

	return len(data), nil
}

func (d *diagnostics) text() string {
	d.mu.Lock()
	defer d.mu.Unlock()

	return escaped(bytes.TrimRight(d.last, " \t\r\n"))
}

// escaped is the end of text with its control characters escaped, in at most
// maxDiagnostics bytes of ASCII.
func escaped(text []byte) string {
	for {
		quoted := strconv.QuoteToASCII(string(text))
		quoted = quoted[1 : len(quoted)-1]

		if len(quoted) <= maxDiagnostics {
			return quoted
		}

		// A byte takes at most 10 bytes, so this never cuts more than it has to.
		const widest = 10

		text = text[(len(quoted)-maxDiagnostics+widest-1)/widest:]
	}
}
