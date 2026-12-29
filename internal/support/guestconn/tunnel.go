// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package guestconn

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"slices"
	"unicode/utf8"
)

// Channel says what a tunnel frame carries. The numbers are those of
// Kubernetes' remote command protocol.
type Channel byte

// The channels of a command's tunnel. The host sends Input, WindowSize and
// EndOfInput, and the guest sends Output, ErrorOutput and Status.
const (
	Input       Channel = 0
	Output      Channel = 1
	ErrorOutput Channel = 2
	Status      Channel = 3
	WindowSize  Channel = 4
	EndOfInput  Channel = 255
)

// MaxPayload is the most bytes of one tunnel frame's payload.
const MaxPayload = 32 << 10

const frameHeader = 3

// Frame is one message of a tunnel.
type Frame struct {
	Channel Channel
	Payload []byte
}

// ReadInput returns the next frame that a host sends. It refuses the channels
// that only a guest may send. An EndOfInput frame carries one byte, 0, which
// names the channel that it closes. Its errors are those of ReadMessage.
func ReadInput(reader io.Reader) (Frame, error) {
	frame, err := readFrame(reader, func(channel Channel) bool {
		return channel == Input || channel == WindowSize || channel == EndOfInput
	})
	if err == nil && frame.Channel == EndOfInput &&
		!bytes.Equal(frame.Payload, []byte{byte(Input)}) {
		return Frame{}, fmt.Errorf("%w: end of input closes only the input channel", ErrMalformed)
	}

	return frame, err
}

// ReadOutput returns the next frame that a guest sends. It refuses the
// channels that only a host may send, and a status that isn't UTF-8. Its
// errors are those of ReadMessage.
func ReadOutput(reader io.Reader) (Frame, error) {
	return readFromGuest(reader, Output, ErrorOutput, Status)
}

// ReadTransfer is ReadOutput for the tunnel of a transfer, where a guest sends
// only Output and Status.
func ReadTransfer(reader io.Reader) (Frame, error) {
	return readFromGuest(reader, Output, Status)
}

func readFromGuest(reader io.Reader, allowed ...Channel) (Frame, error) {
	frame, err := readFrame(reader, func(channel Channel) bool {
		return slices.Contains(allowed, channel)
	})
	if err == nil && frame.Channel == Status && !utf8.Valid(frame.Payload) {
		return Frame{}, fmt.Errorf("%w: status isn't UTF-8", ErrMalformed)
	}

	return frame, err
}

// WriteFrame sends one frame in a single write: the channel, two bytes of
// length, then the payload. A payload has 1 to MaxPayload bytes.
func WriteFrame(writer io.Writer, frame Frame) error {
	length := len(frame.Payload)
	if length == 0 || length > MaxPayload {
		return fmt.Errorf("%w: payload of %d bytes", ErrMalformed, length)
	}

	framed := append(make([]byte, 0, frameHeader+length), byte(frame.Channel))
	framed = binary.BigEndian.AppendUint16(framed, uint16(length))

	_, err := writer.Write(append(framed, frame.Payload...))
	if err != nil {
		return fmt.Errorf("write frame: %w", err)
	}

	return nil
}

// readFrame checks the header before it reads the payload.
func readFrame(reader io.Reader, allowed func(Channel) bool) (Frame, error) {
	var header [frameHeader]byte

	_, err := io.ReadFull(reader, header[:])
	if err != nil {
		return Frame{}, fmt.Errorf("read frame header: %w", err)
	}

	channel := Channel(header[0])
	if !allowed(channel) {
		return Frame{}, fmt.Errorf("%w: channel %d", ErrMalformed, channel)
	}

	length := int(binary.BigEndian.Uint16(header[1:]))
	if length == 0 || length > MaxPayload {
		return Frame{}, fmt.Errorf("%w: payload of %d bytes", ErrMalformed, length)
	}

	payload, err := readBody(reader, length)
	if err != nil {
		return Frame{}, err
	}

	return Frame{Channel: channel, Payload: payload}, nil
}
