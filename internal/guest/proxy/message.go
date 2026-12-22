// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package proxy defines the supervisor and workload proxy wire messages.
// Each connection carries one destination request and its byte stream.
package proxy

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"strings"
)

const (
	MaxName = 253
	MaxData = 16384
)

// Kind identifies a message. A frame contains a kind byte, a big-endian
// two-byte body length, and exactly that many body bytes.
type Kind byte

const (
	Open Kind = iota + 1
	Accepted
	Rejected
	Data
	Close
)

// Protocol identifies the requested transport.
type Protocol byte

const (
	TCP Protocol = 1
	UDP Protocol = 2
)

// Message carries a destination (Open), bytes (Data), or a bodyless signal.
// The Open body contains a protocol byte, a big-endian port, and a name.
type Message struct {
	Kind     Kind
	Protocol Protocol
	Port     uint16
	Name     string
	Bytes    []byte
}

var (
	ErrMessage = errors.New("invalid proxy message")
	ErrSize    = errors.New("invalid proxy message size")
	ErrOrder   = errors.New("unexpected proxy message")
)

const destinationPrefix = 3

func validSize(kind Kind, size int) bool {
	switch kind {
	case Open:
		return size > destinationPrefix && size <= destinationPrefix+MaxName
	case Data:
		return size > 0 && size <= MaxData
	case Accepted, Rejected, Close:
		return size == 0
	default:
		return false
	}
}

func validName(name string) bool {
	if len(name) == 0 || len(name) > MaxName {
		return false
	}
	for label := range strings.SplitSeq(name, ".") {
		if len(label) == 0 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for _, c := range label {
			if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-') {
				return false
			}
		}
	}
	return true
}

func (m Message) valid() bool {
	if m.Kind == Open {
		return len(m.Bytes) == 0 && m.Port != 0 && (m.Protocol == TCP || m.Protocol == UDP) && validName(m.Name)
	}
	return m.Name == "" && m.Port == 0 && m.Protocol == 0 && validSize(m.Kind, len(m.Bytes))
}

// Write writes a complete frame. The caller must close the connection on error.
func Write(w io.Writer, m Message) error {
	if !m.valid() {
		return ErrMessage
	}

	size := len(m.Bytes)
	if m.Kind == Open {
		size = destinationPrefix + len(m.Name)
	}
	frame := make([]byte, 3+size)
	frame[0] = byte(m.Kind)
	binary.BigEndian.PutUint16(frame[1:], uint16(size)) //nolint:gosec // Size is bounded by valid.
	if m.Kind == Open {
		frame[3] = byte(m.Protocol)
		binary.BigEndian.PutUint16(frame[4:], m.Port)
		copy(frame[6:], m.Name)
	} else {
		copy(frame[3:], m.Bytes)
	}

	n, err := w.Write(frame)
	if err != nil {
		return fmt.Errorf("write proxy message: %w", err)
	}
	if n != len(frame) {
		return io.ErrShortWrite
	}
	return nil
}

// Decoder reads one direction of a connection. Any error is terminal.
// Calls must be serialized. The caller closes the transport on error.
type Decoder struct {
	reader io.Reader
	next   Kind
}

// NewSupervisorDecoder expects one Open followed by Data or Close. The
// supervisor must authorize the destination before reading any Data.
func NewSupervisorDecoder(r io.Reader) *Decoder {
	return &Decoder{reader: r, next: Open}
}

// NewProxyDecoder expects Accepted or Rejected, followed by Data or Close
// only if accepted.
func NewProxyDecoder(r io.Reader) *Decoder {
	return &Decoder{reader: r, next: Accepted}
}

func allowed(next, kind Kind) bool {
	switch next {
	case Open:
		return kind == Open
	case Accepted:
		return kind == Accepted || kind == Rejected
	case Data:
		return kind == Data || kind == Close
	default:
		return false
	}
}

// Read checks the kind and its length before reading or allocating the body.
func (d *Decoder) Read() (Message, error) {
	next := d.next
	d.next = 0
	if next == 0 {
		return Message{}, ErrOrder
	}

	var header [3]byte
	if _, err := io.ReadFull(d.reader, header[:]); err != nil {
		return Message{}, fmt.Errorf("read proxy header: %w", err)
	}
	kind := Kind(header[0])
	size := int(binary.BigEndian.Uint16(header[1:]))
	if !allowed(next, kind) {
		return Message{}, ErrOrder
	}
	if !validSize(kind, size) {
		return Message{}, ErrSize
	}

	body := make([]byte, size)
	if _, err := io.ReadFull(d.reader, body); err != nil {
		return Message{}, fmt.Errorf("read proxy body: %w", err)
	}
	m := Message{Kind: kind}
	switch kind {
	case Open:
		m.Protocol = Protocol(body[0])
		m.Port = binary.BigEndian.Uint16(body[1:])
		m.Name = string(body[destinationPrefix:])
	case Data:
		m.Bytes = body
	}
	if !m.valid() {
		return Message{}, ErrMessage
	}
	if kind != Close && kind != Rejected {
		d.next = Data
	}
	return m, nil
}
