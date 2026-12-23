// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package guestconn_test

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"testing"

	"go.tbhb.dev/afakt/internal/support/guestconn"
)

// checkCuts reads every proper prefix of one framed message or frame.
func checkCuts(t *testing.T, framed []byte, read func(io.Reader) error) {
	t.Helper()

	err := read(bytes.NewReader(nil))
	if !errors.Is(err, io.EOF) {
		t.Fatalf("empty stream: %v", err)
	}

	for cut := 1; cut < len(framed); cut++ {
		err = read(bytes.NewReader(framed[:cut]))
		if !errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, guestconn.ErrMalformed) {
			t.Fatalf("cut after %d bytes: %v", cut, err)
		}
	}
}

func readMessage(reader io.Reader) error {
	_, err := guestconn.ReadMessage(reader)
	if err != nil {
		return fmt.Errorf("read: %w", err)
	}

	return nil
}

func TestMessage(t *testing.T) {
	t.Parallel()

	for _, message := range [][]byte{[]byte("{}"), bytes.Repeat([]byte("a"), guestconn.MaxMessage)} {
		var stream bytes.Buffer

		err := guestconn.WriteMessage(&stream, message)
		if err != nil {
			t.Fatal(err)
		}

		framed := bytes.Clone(stream.Bytes())

		got, err := guestconn.ReadMessage(&stream)
		if err != nil || !bytes.Equal(got, message) || stream.Len() != 0 {
			t.Fatalf(
				"read %d of %d bytes with %d left: %v",
				len(got),
				len(message),
				stream.Len(),
				err,
			)
		}

		if len(message) < 16 {
			checkCuts(t, framed, readMessage)
		}
	}
}

func TestMessageLengthRefused(t *testing.T) {
	t.Parallel()

	for _, header := range []string{"\x00\x00\x00\x00", "\x00\x01\x00\x01", "\xff\xff\xff\xff"} {
		err := readMessage(bytes.NewReader([]byte(header + "body")))
		if !errors.Is(err, guestconn.ErrMalformed) {
			t.Errorf("header %q: %v", header, err)
		}
	}

	for _, size := range []int{0, guestconn.MaxMessage + 1} {
		var stream bytes.Buffer

		err := guestconn.WriteMessage(&stream, make([]byte, size))
		if !errors.Is(err, guestconn.ErrMalformed) || stream.Len() != 0 {
			t.Errorf("wrote %d of %d bytes: %v", stream.Len(), size, err)
		}
	}
}

// largestRead records the largest buffer that a reader was asked to fill.
type largestRead struct {
	reader io.Reader
	size   int
}

func (l *largestRead) Read(buffer []byte) (int, error) {
	l.size = max(l.size, len(buffer))

	return l.reader.Read(buffer) //nolint:wrapcheck // The reader under test must see io.EOF itself.
}

func TestLengthAloneAllocatesLittle(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		header string
		read   func(io.Reader) error
	}{
		"message": {"\x00\x01\x00\x00", readMessage},
		"input":   {"\x00\x80\x00", discard(guestconn.ReadInput)},
		"output":  {"\x01\x80\x00", discard(guestconn.ReadOutput)},
	} {
		stream := &largestRead{reader: bytes.NewReader([]byte(test.header + "a")), size: 0}

		err := test.read(stream)
		if !errors.Is(err, io.ErrUnexpectedEOF) || stream.size > 4<<10 {
			t.Errorf("%s: a buffer of %d bytes for 1 byte: %v", name, stream.size, err)
		}
	}
}
