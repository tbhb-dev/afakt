// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package strictjson checks bounded JSON objects and validates them against
// compiled schemas.
package strictjson

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// Limits bounds the input size and the number of nested objects and arrays,
// counting the root object as depth one.
type Limits struct {
	Bytes int
	Depth int
}

// maxDetail bounds an error's text about a message, which can quote the
// sender and so must stay small in a log.
const maxDetail = 256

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

// Scan checks that data is one JSON object within the byte and depth limits,
// in UTF-8, and without a duplicate member. A message with a duplicate member
// and another fault is ErrMalformed.
func Scan(data []byte, limits Limits) error {
	if len(data) > limits.Bytes {
		return refuse(ErrMalformed, errSize)
	}

	err := scan(data, limits.Depth)
	if err == nil {
		return nil
	}

	if !errors.Is(err, jsontext.ErrDuplicateName) {
		return refuse(ErrMalformed, err)
	}

	// The first pass stopped at the duplicate, so read the rest too.
	rest := scan(data, limits.Depth, jsontext.AllowDuplicateNames(true))
	if rest != nil {
		return refuse(ErrMalformed, rest)
	}

	return refuse(ErrDuplicate, err)
}

// decodeInto decodes a scanned message into value, which stays as it was
// after an error. Member names match exactly, and an unknown one is refused. It
// checks no limit of a field and no missing field.
func decodeInto[T any](value *T, data []byte) error {
	var decoded T

	err := json.Unmarshal(data, &decoded, json.RejectUnknownMembers(true))
	if err != nil {
		return Invalid(err)
	}

	*value = decoded

	return nil
}

// Invalid returns ErrInvalid with the text of err, cut short.
func Invalid(err error) error {
	return refuse(ErrInvalid, err)
}

func scan(data []byte, maxDepth int, options ...jsontext.Options) error {
	decoder := jsontext.NewDecoder(bytes.NewReader(data), options...)
	if decoder.PeekKind() != jsontext.KindBeginObject {
		return errObject
	}

	for {
		_, err := decoder.ReadToken()
		if err != nil {
			return fmt.Errorf("scan: %w", err)
		}

		if decoder.StackDepth() > maxDepth {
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
