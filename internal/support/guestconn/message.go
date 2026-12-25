// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package guestconn

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
)

// MaxMessage is the most bytes of one control message.
const MaxMessage = 64 << 10

// CACertificatePath is where a container finds the certificate of its
// workload's authority, if the host sent one.
const CACertificatePath = "/.afakt/ca/afakt.pem"

// NetworkStatementPath is where a container reads what its programs can reach.
// Agents and people read it, so the guest writes it with the names that its name
// server gets.
const NetworkStatementPath = "/.afakt/info/network.md"

const messageHeader = 4

// ErrMalformed reports a message or a frame that breaks the format.
var ErrMalformed = errors.New("malformed frame")

// ReadMessage returns the next control message: four bytes of length, then
// that many bytes. The error matches io.EOF when the reader ends between two
// messages, and io.ErrUnexpectedEOF when it ends within one. After any error
// the stream has no known position, so the caller closes it.
func ReadMessage(reader io.Reader) ([]byte, error) {
	var header [messageHeader]byte

	_, err := io.ReadFull(reader, header[:])
	if err != nil {
		return nil, fmt.Errorf("read message length: %w", err)
	}

	length := binary.BigEndian.Uint32(header[:])
	if length == 0 || length > MaxMessage {
		return nil, fmt.Errorf("%w: message of %d bytes", ErrMalformed, length)
	}

	return readBody(reader, int(length))
}

// WriteMessage sends one control message in a single write.
func WriteMessage(writer io.Writer, message []byte) error {
	if len(message) == 0 || len(message) > MaxMessage {
		return fmt.Errorf("%w: message of %d bytes", ErrMalformed, len(message))
	}

	framed := make([]byte, messageHeader, messageHeader+len(message))
	binary.BigEndian.PutUint32(framed, uint32(len(message))) //nolint:gosec // At most MaxMessage.

	_, err := writer.Write(append(framed, message...))
	if err != nil {
		return fmt.Errorf("write message: %w", err)
	}

	return nil
}

// readBody reads the bytes that a header announced. Its buffer grows as they
// arrive, so a length alone costs the reader no memory.
func readBody(reader io.Reader, length int) ([]byte, error) {
	body, err := io.ReadAll(io.LimitReader(reader, int64(length)))
	if err == nil && len(body) < length {
		err = io.ErrUnexpectedEOF
	}

	if err != nil {
		return nil, fmt.Errorf("read %d bytes: %w", length, err)
	}

	return body, nil
}
