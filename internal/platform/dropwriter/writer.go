// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package dropwriter passes output on without ever waiting for its reader, and drops what the reader is too slow for.
package dropwriter

import (
	"bytes"
	"io"
	"time"
)

// lines is a writer for a reader that may never take them, such as a pipe that's full.
type lines chan []byte

// newWriter returns a writer that passes each write on to out and never waits for it. It keeps
// at most as many writes as buffered, and drops more. The caller has to call the function that
// it returns after its last write. That waits until out has taken them all, but not longer than wait.
func newWriter(out io.Writer, buffered int, wait time.Duration) (io.Writer, func()) {
	kept, written := make(lines, buffered), make(chan struct{})

	go func() {
		defer close(written)

		for line := range kept {
			_, _ = out.Write(line) // Nowhere is left to report it.
		}
	}()

	return kept, func() {
		close(kept)

		select {
		case <-written:
		case <-time.After(wait):
		}
	}
}

func (l lines) Write(line []byte) (int, error) {
	select {
	case l <- bytes.Clone(line):
	default:
	}

	return len(line), nil
}
