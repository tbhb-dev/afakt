// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package secret

import (
	"encoding/json/v2"
	"fmt"
	"io"
	"log/slog"
	"maps"
)

// Data has the fields of one secret, which the schema of its type describes. It formats,
// logs, and encodes as [secret]. Only Text and Encode give out what it holds.
type Data struct {
	// A function, as in [Bytes].
	reveal func() map[string]any
}

// NewData holds a copy of fields. Their names and values are the members of a JSON object.
func NewData(fields map[string]any) Data {
	kept := maps.Clone(fields)

	return Data{reveal: func() map[string]any { return kept }}
}

// TextData returns data with one field of text.
func TextData(field, text string) Data { return NewData(map[string]any{field: text}) }

// DecodeData reads an encoded JSON object. It refuses bytes that aren't UTF-8 and half of a
// surrogate pair, and repairs neither. Its error holds nothing of the input.
func DecodeData(encoded []byte) (Data, error) {
	var fields map[string]any

	err := json.Unmarshal(encoded, &fields)
	if err != nil || fields == nil {
		return Data{}, dataError("data", "NotObject")
	}

	return NewData(fields), nil
}

// Text returns the text of a field, or "" if there's no such field of text.
func (d Data) Text(field string) string {
	text, _ := d.fields()[field].(string)

	return text
}

// Whole returns the number of a field, or 0 if there's no such field of a number. The schema
// of a type makes sure that the number of a whole one has no fraction.
func (d Data) Whole(field string) int64 {
	number, _ := d.fields()[field].(float64)

	return int64(number)
}

// Encode returns the data as the JSON object that the secret store keeps. It refuses text that
// isn't UTF-8.
func (d Data) Encode() ([]byte, error) {
	encoded, err := json.Marshal(d.fields(), json.Deterministic(true))
	if err != nil {
		return nil, dataError("data", "NotUTF8")
	}

	return encoded, nil
}

// Format covers every verb of fmt.
func (Data) Format(state fmt.State, _ rune) { _, _ = io.WriteString(state, redacted) }

// String implements fmt.Stringer.
func (Data) String() string { return redacted }

// MarshalText covers encoding/json and other text encodings.
func (Data) MarshalText() ([]byte, error) { return []byte(redacted), nil }

// LogValue implements slog.LogValuer.
func (Data) LogValue() slog.Value { return slog.StringValue(redacted) }

func (d Data) fields() map[string]any {
	if d.reveal == nil {
		return map[string]any{}
	}

	return d.reveal()
}

// dataError names a field of the schema, or data itself, and the broken rule. It never names
// a field that the schema doesn't have, because that name could be a pasted token.
func dataError(field, rule string) error {
	return &Error{Code: ValueInvalid, Detail: field + ": " + rule}
}
