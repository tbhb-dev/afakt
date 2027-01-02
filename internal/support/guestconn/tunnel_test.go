// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package guestconn_test

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"slices"
	"testing"

	"go.tbhb.dev/afakt/internal/support/guestconn"
)

// discard drops the frame that a reader returns.
func discard(read func(io.Reader) (guestconn.Frame, error)) func(io.Reader) error {
	return func(reader io.Reader) error {
		_, err := read(reader)
		if err != nil {
			return fmt.Errorf("read: %w", err)
		}

		return nil
	}
}

func TestFrame(t *testing.T) {
	t.Parallel()

	full := bytes.Repeat([]byte("a"), guestconn.MaxPayload)

	for _, test := range []struct {
		frame guestconn.Frame
		read  func(io.Reader) (guestconn.Frame, error)
	}{
		{guestconn.Frame{Channel: guestconn.Input, Payload: full}, guestconn.ReadInput},
		{guestconn.Frame{Channel: guestconn.WindowSize, Payload: []byte("{}")}, guestconn.ReadInput},
		{guestconn.Frame{Channel: guestconn.EndOfInput, Payload: []byte{0}}, guestconn.ReadInput},
		{guestconn.Frame{Channel: guestconn.Output, Payload: full}, guestconn.ReadOutput},
		{guestconn.Frame{Channel: guestconn.ErrorOutput, Payload: []byte{0xff}}, guestconn.ReadOutput},
		{guestconn.Frame{Channel: guestconn.Status, Payload: []byte("{}")}, guestconn.ReadOutput},
	} {
		var stream bytes.Buffer

		err := guestconn.WriteFrame(&stream, test.frame)
		if err != nil {
			t.Fatal(err)
		}

		framed := bytes.Clone(stream.Bytes())

		got, err := test.read(&stream)
		if err != nil || got.Channel != test.frame.Channel ||
			!bytes.Equal(got.Payload, test.frame.Payload) {
			t.Fatalf("channel %d: read channel %d: %v", test.frame.Channel, got.Channel, err)
		}

		if len(framed) < 16 {
			checkCuts(t, framed, discard(test.read))
		}
	}
}

func TestChannelRefused(t *testing.T) {
	t.Parallel()

	inputs := []guestconn.Channel{guestconn.Input, guestconn.WindowSize, guestconn.EndOfInput}
	outputs := []guestconn.Channel{guestconn.Output, guestconn.ErrorOutput, guestconn.Status}
	transfers := []guestconn.Channel{guestconn.Output, guestconn.Status}

	for number := range 256 {
		channel := guestconn.Channel(number)
		framed := []byte{byte(number), 0, 1, 0}

		for name, test := range map[string]struct {
			allowed []guestconn.Channel
			read    func(io.Reader) error
		}{
			"input":    {inputs, discard(guestconn.ReadInput)},
			"output":   {outputs, discard(guestconn.ReadOutput)},
			"transfer": {transfers, discard(guestconn.ReadTransfer)},
		} {
			err := test.read(bytes.NewReader(framed))
			if refused := errors.Is(
				err,
				guestconn.ErrMalformed,
			); refused == slices.Contains(
				test.allowed,
				channel,
			) {
				t.Errorf("%s channel %d: %v", name, number, err)
			}
		}
	}
}

func TestFrameRefused(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		framed string
		read   func(io.Reader) error
	}{
		"empty input":          {"\x00\x00\x00", discard(guestconn.ReadInput)},
		"empty output":         {"\x01\x00\x00", discard(guestconn.ReadOutput)},
		"long input":           {"\x00\x80\x01", discard(guestconn.ReadInput)},
		"long output":          {"\x01\xff\xff", discard(guestconn.ReadOutput)},
		"end of another":       {"\xff\x00\x01\x01", discard(guestconn.ReadInput)},
		"long end of input":    {"\xff\x00\x02\x00\x00", discard(guestconn.ReadInput)},
		"status that's binary": {"\x03\x00\x01\xff", discard(guestconn.ReadOutput)},
		"binary end":           {"\x03\x00\x01\xff", discard(guestconn.ReadTransfer)},
	} {
		err := test.read(bytes.NewReader([]byte(test.framed)))
		if !errors.Is(err, guestconn.ErrMalformed) {
			t.Errorf("%s: %v", name, err)
		}
	}

	for _, size := range []int{0, guestconn.MaxPayload + 1} {
		var stream bytes.Buffer

		err := guestconn.WriteFrame(
			&stream,
			guestconn.Frame{Channel: guestconn.Output, Payload: make([]byte, size)},
		)
		if !errors.Is(err, guestconn.ErrMalformed) || stream.Len() != 0 {
			t.Errorf("wrote %d of %d bytes: %v", stream.Len(), size, err)
		}
	}
}
