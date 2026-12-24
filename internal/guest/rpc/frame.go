// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package rpc

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"

	"google.golang.org/protobuf/encoding/protowire"

	"go.tbhb.dev/afakt/internal/support/wire"
)

const (
	maxFrame   = 65536
	headerSize = 4
	kindTag    = 10
	dataTag    = 18
	offsetTag  = 24
)

var errField = errors.New("unknown guest field")

// ErrSize indicates that a peer exceeded the frame limit.
var ErrSize = errors.New("guest frame exceeds 65536 bytes")

// Frame carries one event or request on a call stream.
type Frame struct {
	Kind   string
	Data   []byte
	Offset uint64
}

// Reason is the text of an error frame, short and quoted for a log or an error.
func (f Frame) Reason() string { return wire.Quote(string(f.Data)) }

// Send uses the three fields of afakt.guest.v1.Frame without generated code.
func Send(writer io.Writer, frame Frame) error {
	buf := protowire.AppendString([]byte{0, 0, 0, 0, kindTag}, frame.Kind)
	buf = protowire.AppendBytes(append(buf, dataTag), frame.Data)

	buf = protowire.AppendVarint(append(buf, offsetTag), frame.Offset)
	if len(buf)-headerSize > maxFrame {
		return ErrSize
	}

	binary.BigEndian.PutUint32(
		buf,
		uint32(len(buf)-headerSize), //nolint:gosec // Bounded by maxFrame.
	)

	_, err := writer.Write(buf)
	if err != nil {
		return fmt.Errorf("write frame: %w", err)
	}

	return nil
}

// Read rejects oversized frames before allocating their payload.
func Read(reader io.Reader) (Frame, error) {
	var header [4]byte

	_, err := io.ReadFull(reader, header[:])
	if err != nil {
		return Frame{}, fmt.Errorf("read length: %w", err)
	}

	n := binary.BigEndian.Uint32(header[:])
	if n > maxFrame {
		return Frame{}, ErrSize
	}

	buf := make([]byte, n)

	_, err = io.ReadFull(reader, buf)
	if err != nil {
		return Frame{}, fmt.Errorf("read frame: %w", err)
	}

	var frame Frame

	for len(buf) > 0 {
		tag := buf[0]
		buf = buf[1:]

		var size int

		switch tag {
		case kindTag:
			frame.Kind, size = protowire.ConsumeString(buf)
		case dataTag:
			frame.Data, size = protowire.ConsumeBytes(buf)
		case offsetTag:
			frame.Offset, size = protowire.ConsumeVarint(buf)
		default:
			return Frame{}, errField
		}

		if size < 0 {
			return Frame{}, fmt.Errorf("decode frame: %w", protowire.ParseError(size))
		}

		buf = buf[size:]
	}

	return frame, nil
}
