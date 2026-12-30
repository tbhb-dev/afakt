// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package wire reads the JSON of the messages on the guest connection. The
// guest and the host both use it, so it keeps to the standard library.
package wire

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/support/guestconn"
)

const (
	// MaxDepth is the most objects and arrays of a message inside each other.
	MaxDepth = 32
	// MaxMessage is the most bytes of a message without a limit of its own.
	MaxMessage = guestconn.MaxMessage
	// maxDetail bounds an error's text about a message, which can quote the
	// sender and so must stay small in a log.
	maxDetail = 256
)

var (
	// ErrMalformed reports a message that is too large or too deep, or that
	// isn't one JSON object in UTF-8.
	ErrMalformed = errors.New("malformed message")
	// ErrDuplicate reports a sound message with a member name twice in one object.
	ErrDuplicate = errors.New("duplicate member in message")
	// ErrInvalid reports a message that doesn't fit its type.
	ErrInvalid = errors.New("invalid message")
)

var (
	errSize     = errors.New("over the size limit")
	errDepth    = errors.New("over the depth limit")
	errObject   = errors.New("not a JSON object")
	errTrailing = errors.New("data after the object")
)

// Scan checks that data is one JSON object of at most limit bytes and [MaxDepth],
// in UTF-8, and without a duplicate member. A message with a duplicate member
// and another fault is ErrMalformed.
func Scan(data []byte, limit int) error {
	if len(data) > limit {
		return refuse(ErrMalformed, errSize)
	}

	err := scan(data)
	if err == nil {
		return nil
	}

	if !errors.Is(err, jsontext.ErrDuplicateName) {
		return refuse(ErrMalformed, err)
	}

	// The first pass stopped at the duplicate, so read the rest too.
	rest := scan(data, jsontext.AllowDuplicateNames(true))
	if rest != nil {
		return refuse(ErrMalformed, rest)
	}

	return refuse(ErrDuplicate, err)
}

// Decode scans a message of up to [MaxMessage] bytes and decodes it into a T.
// Member names match exactly, and an unknown one is refused. It checks no limit of
// a field and no missing field.
//
//nolint:ireturn // The caller's own type.
func Decode[T any](data []byte) (T, error) {
	return decode[T](data, MaxMessage, json.RejectUnknownMembers(true))
}

// DecodeInto is Decode for a message of up to limit bytes.
func DecodeInto[T any](value *T, data []byte, limit int) error {
	decoded, err := decode[T](data, limit, json.RejectUnknownMembers(true))
	*value = decoded

	return err
}

// DecodeHelloResult is Decode for the answer to hello, the one message whose
// unknown members a guest ignores, because nothing is agreed before it.
func DecodeHelloResult(data []byte) (guestv1.HelloResult, error) {
	return decode[guestv1.HelloResult](data, MaxMessage)
}

// Invalid returns ErrInvalid with the text of err, cut short.
func Invalid(err error) error {
	return refuse(ErrInvalid, err)
}

//nolint:ireturn // The caller's own type.
func decode[T any](data []byte, limit int, options ...json.Options) (T, error) {
	var value, zero T

	err := Scan(data, limit)
	if err != nil {
		return zero, err
	}

	err = json.Unmarshal(data, &value, options...)
	if err != nil {
		return zero, Invalid(err)
	}

	return value, nil
}

func scan(data []byte, options ...jsontext.Options) error {
	decoder := jsontext.NewDecoder(bytes.NewReader(data), options...)
	if decoder.PeekKind() != jsontext.KindBeginObject {
		return errObject
	}

	for {
		_, err := decoder.ReadToken()
		if err != nil {
			return fmt.Errorf("scan: %w", err)
		}

		if decoder.StackDepth() > MaxDepth {
			return errDepth
		}

		if decoder.StackDepth() == 0 {
			break
		}
	}

	_, err := decoder.ReadToken()
	if !errors.Is(err, io.EOF) {
		return errTrailing
	}

	return nil
}

// refuse drops the chain of err, so that no caller can print its full text.
func refuse(kind, err error) error {
	return fmt.Errorf("%w: %s", kind, Quote(err.Error()))
}

// Quote cuts text from the other side short and quotes it, so that nothing in it
// can break a log line. It cuts before it quotes, so that no escape is cut in
// half.
func Quote(text string) string {
	text = text[:min(len(text), maxDetail)]

	for len(strconv.QuoteToGraphic(text)) > maxDetail {
		text = text[:len(text)-1]
	}

	return strconv.QuoteToGraphic(strings.ToValidUTF8(text, ""))
}
