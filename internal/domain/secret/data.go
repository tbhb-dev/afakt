// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package secret

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"log/slog"
)

// ErrInvalidData is the only error of data that can't be read or written, because the
// error of a JSON coder can quote a value.
var ErrInvalidData = errors.New("invalid secret data")

// Data holds the fields of one secret, which the schema of its type describes. It
// formats, logs, and encodes as [secret]. Only Fields, Text, and Encode give out what
// it holds.
type Data struct {
	// A function, because fmt prints what a pointer or a slice field holds.
	encoded func() []byte
}

// NewData holds the fields. Text that isn't valid UTF-8 is refused, and never repaired.
func NewData(fields map[string]any) (Data, error) {
	encoded, err := json.Marshal(fields, json.Deterministic(true))
	if err != nil {
		return Data{}, ErrInvalidData
	}

	return Data{encoded: func() []byte { return append([]byte(nil), encoded...) }}, nil
}

// TextData is data with one field of text.
func TextData(field string, text []byte) (Data, error) {
	return NewData(map[string]any{field: string(text)})
}

// DecodeData reads one JSON object in UTF-8 without a name twice.
func DecodeData(encoded []byte) (Data, error) {
	var fields map[string]jsontext.Value

	err := json.Unmarshal(encoded, &fields)
	if err != nil || fields == nil {
		return Data{}, ErrInvalidData
	}

	object := make(map[string]any, len(fields))
	for name, value := range fields {
		object[name] = value
	}

	return NewData(object)
}

// Encode returns the data as the secret store keeps it.
func (d Data) Encode() []byte {
	if d.encoded == nil {
		return nil
	}

	return d.encoded()
}

// Fields returns each field's value in JSON.
func (d Data) Fields() map[string]jsontext.Value {
	var fields map[string]jsontext.Value

	// Only NewData writes what's read here, and the zero Data has no fields.
	if json.Unmarshal(d.Encode(), &fields) != nil {
		return nil
	}

	return fields
}

// Text returns a field that holds text, or no bytes.
func (d Data) Text(field string) Bytes {
	var text string

	value := d.Fields()[field]
	if value.Kind() != jsontext.KindString || json.Unmarshal(value, &text) != nil {
		return Bytes{}
	}

	return NewBytes([]byte(text))
}

// Format covers every verb of fmt.
func (Data) Format(state fmt.State, _ rune) { _, _ = io.WriteString(state, redacted) }

// String implements fmt.Stringer.
func (Data) String() string { return redacted }

// MarshalText covers encoding/json and other text encodings.
func (Data) MarshalText() ([]byte, error) { return []byte(redacted), nil }

// LogValue implements slog.LogValuer.
func (Data) LogValue() slog.Value { return slog.StringValue(redacted) }
