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
	"net/netip"
	"strings"
)

// Maximum name and data body sizes in bytes.
const (
	MaxName = 253
	MaxData = 16384
)

// Kind identifies a message. A frame contains a kind byte, a big-endian
// two-byte body length, and exactly that many body bytes.
type Kind byte

// Supported message kinds.
const (
	Open     Kind = 1
	Accepted Kind = 2
	Rejected Kind = 3
	Data     Kind = 4
	Close    Kind = 5
)

// Protocol identifies the requested transport.
type Protocol byte

// Supported transport protocols.
const (
	TCP Protocol = 1
	UDP Protocol = 2
)

// Message carries a destination (Open), bytes (Data), or a bodyless signal.
// The Open body contains a protocol byte, a big-endian port, and a name.
// Name is a lowercase host name or a canonical dotted-decimal IPv4 address.
// The supervisor can distinguish addresses from host names with netip.ParseAddr.
type Message struct {
	Kind     Kind
	Protocol Protocol
	Port     uint16
	Name     string
	Bytes    []byte
}

// Errors indicate malformed messages, invalid body sizes, or invalid order.
var (
	ErrMessage = errors.New("invalid proxy message")
	ErrSize    = errors.New("invalid proxy message size")
	ErrOrder   = errors.New("unexpected proxy message")
)

const (
	headerSize        = 3
	destinationPrefix = 3
)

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
		if !validLabel(label) {
			return false
		}
	}

	// Reserve numeric final labels for canonical IPv4 addresses. Resolvers
	// can interpret other numeric spellings as addresses as well.
	lastLabel := name[strings.LastIndexByte(name, '.')+1:]
	if numericLabel(lastLabel) {
		addr, err := netip.ParseAddr(name)

		return err == nil && addr.Is4()
	}

	return true
}

func numericLabel(label string) bool {
	if digits, ok := strings.CutPrefix(label, "0x"); ok {
		return strings.Trim(digits, "0123456789abcdef") == ""
	}

	return strings.Trim(label, "0123456789") == ""
}

func validLabel(label string) bool {
	const maxLabel = 63
	if len(label) == 0 || len(label) > maxLabel || label[0] == '-' || label[len(label)-1] == '-' {
		return false
	}

	for _, c := range label {
		if !validNameChar(c) {
			return false
		}
	}

	return true
}

func validNameChar(c rune) bool {
	return c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-'
}

func (m Message) valid() bool {
	if m.Kind == Open {
		return len(m.Bytes) == 0 && m.Port != 0 &&
			(m.Protocol == TCP || m.Protocol == UDP) && validName(m.Name)
	}

	return m.Name == "" && m.Port == 0 && m.Protocol == 0 && validSize(m.Kind, len(m.Bytes))
}

// Write writes a complete frame. The caller must close the connection on error.
func Write(writer io.Writer, message Message) error {
	if !message.valid() {
		return ErrMessage
	}

	size := len(message.Bytes)
	if message.Kind == Open {
		size = destinationPrefix + len(message.Name)
	}

	frame := make([]byte, headerSize+size)
	frame[0] = byte(message.Kind)
	binary.BigEndian.PutUint16(frame[1:], uint16(size)) //nolint:gosec // Size is bounded by valid.

	body := frame[headerSize:]
	if message.Kind == Open {
		body[0] = byte(message.Protocol)
		binary.BigEndian.PutUint16(body[1:], message.Port)
		copy(body[destinationPrefix:], message.Name)
	} else {
		copy(body, message.Bytes)
	}

	n, err := writer.Write(frame)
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
// The caller must set read deadlines on the transport to bound blocking reads.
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
	return next == Open && kind == Open ||
		next == Accepted && (kind == Accepted || kind == Rejected) ||
		next == Data && (kind == Data || kind == Close)
}

// Read checks the kind and its length before reading or allocating the body.
func (d *Decoder) Read() (Message, error) {
	next := d.next
	d.next = 0

	if next == 0 {
		return Message{}, ErrOrder
	}

	message, err := readFrame(d.reader, next)
	if err != nil {
		return Message{}, err
	}

	if message.Kind != Close && message.Kind != Rejected {
		d.next = Data
	}

	return message, nil
}

func readFrame(reader io.Reader, next Kind) (Message, error) {
	var header [headerSize]byte

	_, err := io.ReadFull(reader, header[:])
	if err != nil {
		return Message{}, fmt.Errorf("read proxy header: %w", err)
	}

	kind := Kind(header[0])
	if !allowed(next, kind) {
		return Message{}, ErrOrder
	}

	size := int(binary.BigEndian.Uint16(header[1:]))
	if !validSize(kind, size) {
		return Message{}, ErrSize
	}

	body := make([]byte, size)

	_, err = io.ReadFull(reader, body)
	if err != nil {
		return Message{}, fmt.Errorf("read proxy body: %w", err)
	}

	return decode(kind, body)
}

func decode(kind Kind, body []byte) (Message, error) {
	var message Message

	message.Kind = kind

	switch kind {
	case Open:
		message.Protocol = Protocol(body[0])
		message.Port = binary.BigEndian.Uint16(body[1:])
		message.Name = string(body[destinationPrefix:])
	case Data:
		message.Bytes = body
	case Accepted, Rejected, Close:
	}

	if !message.valid() {
		return Message{}, ErrMessage
	}

	return message, nil
}
