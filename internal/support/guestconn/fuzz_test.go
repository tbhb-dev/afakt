// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package guestconn_test

import (
	"bytes"
	"fmt"
	"io"
	"testing"

	"go.tbhb.dev/afakt/internal/support/guestconn"
)

// readAndRewrite reads data to its first error. Each read stays within limit,
// and what it accepts writes back as the bytes that it took.
func readAndRewrite(t *testing.T, data []byte, limit int, next func(io.Reader, io.Writer) error) {
	t.Helper()

	reader := bytes.NewReader(data)

	var written bytes.Buffer

	for {
		before := reader.Len()
		err := next(reader, &written)

		if taken := before - reader.Len(); taken > limit {
			t.Fatalf("one read took %d bytes", taken)
		}

		if err != nil {
			break
		}
	}

	if !bytes.HasPrefix(data, written.Bytes()) {
		t.Fatalf("wrote back %q of %q", written.Bytes(), data)
	}
}

func rewriteMessage(reader io.Reader, writer io.Writer) error {
	message, err := guestconn.ReadMessage(reader)
	if err != nil {
		return fmt.Errorf("read: %w", err)
	}

	return guestconn.WriteMessage(writer, message) //nolint:wrapcheck // Only its being nil matters.
}

func FuzzReadMessage(f *testing.F) {
	f.Fuzz(func(t *testing.T, data []byte) {
		readAndRewrite(t, data, 4+guestconn.MaxMessage, rewriteMessage)
	})
}

func fuzzFrames(f *testing.F, read func(io.Reader) (guestconn.Frame, error)) {
	f.Helper()

	rewrite := func(reader io.Reader, writer io.Writer) error {
		frame, err := read(reader)
		if err != nil {
			return fmt.Errorf("read: %w", err)
		}

		return guestconn.WriteFrame(writer, frame) //nolint:wrapcheck // Only its being nil matters.
	}

	f.Fuzz(func(t *testing.T, data []byte) {
		readAndRewrite(t, data, 3+guestconn.MaxPayload, rewrite)
	})
}

func FuzzReadInput(f *testing.F) { fuzzFrames(f, guestconn.ReadInput) }

func FuzzReadOutput(f *testing.F) { fuzzFrames(f, guestconn.ReadOutput) }
