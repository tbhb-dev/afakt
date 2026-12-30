// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package controlwire_test

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"slices"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/controlwire"
)

// discard drops the frame that a reader returns.
func discard(read func(io.Reader) (controlwire.Frame, error)) func(io.Reader) error {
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

	full := bytes.Repeat([]byte("a"), controlwire.MaxPayload)

	for _, test := range []struct {
		frame controlwire.Frame
		read  func(io.Reader) (controlwire.Frame, error)
	}{
		{controlwire.Frame{Channel: controlwire.Input, Payload: full}, controlwire.ReadInput},
		{controlwire.Frame{Channel: controlwire.WindowSize, Payload: []byte("{}")}, controlwire.ReadInput},
		{controlwire.Frame{Channel: controlwire.EndOfInput, Payload: []byte{0}}, controlwire.ReadInput},
		{controlwire.Frame{Channel: controlwire.Output, Payload: full}, controlwire.ReadOutput},
		{controlwire.Frame{Channel: controlwire.ErrorOutput, Payload: []byte{0xff}}, controlwire.ReadOutput},
		{controlwire.Frame{Channel: controlwire.Status, Payload: []byte("{}")}, controlwire.ReadOutput},
	} {
		var stream bytes.Buffer

		err := controlwire.WriteFrame(&stream, test.frame)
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

	inputs := []controlwire.Channel{
		controlwire.Input,
		controlwire.WindowSize,
		controlwire.EndOfInput,
	}
	outputs := []controlwire.Channel{
		controlwire.Output,
		controlwire.ErrorOutput,
		controlwire.Status,
	}

	for number := range 256 {
		channel := controlwire.Channel(number)
		framed := []byte{byte(number), 0, 1, 0}

		for name, test := range map[string]struct {
			allowed []controlwire.Channel
			read    func(io.Reader) error
		}{
			"input":  {inputs, discard(controlwire.ReadInput)},
			"output": {outputs, discard(controlwire.ReadOutput)},
		} {
			err := test.read(bytes.NewReader(framed))
			if refused := errors.Is(
				err,
				controlwire.ErrMalformedFrame,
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
		"empty input":          {"\x00\x00\x00", discard(controlwire.ReadInput)},
		"empty output":         {"\x01\x00\x00", discard(controlwire.ReadOutput)},
		"long input":           {"\x00\x80\x01", discard(controlwire.ReadInput)},
		"long output":          {"\x01\xff\xff", discard(controlwire.ReadOutput)},
		"end of another":       {"\xff\x00\x01\x01", discard(controlwire.ReadInput)},
		"long end of input":    {"\xff\x00\x02\x00\x00", discard(controlwire.ReadInput)},
		"status that's binary": {"\x03\x00\x01\xff", discard(controlwire.ReadOutput)},
	} {
		err := test.read(bytes.NewReader([]byte(test.framed)))
		if !errors.Is(err, controlwire.ErrMalformedFrame) {
			t.Errorf("%s: %v", name, err)
		}
	}

	for _, size := range []int{0, controlwire.MaxPayload + 1} {
		var stream bytes.Buffer

		err := controlwire.WriteFrame(
			&stream,
			controlwire.Frame{Channel: controlwire.Output, Payload: make([]byte, size)},
		)
		if !errors.Is(err, controlwire.ErrMalformedFrame) || stream.Len() != 0 {
			t.Errorf("wrote %d of %d bytes: %v", stream.Len(), size, err)
		}
	}
}
