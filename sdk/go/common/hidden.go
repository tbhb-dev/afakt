// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package common

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
)

const hidden = "[secret]"

var errNilHiddenJSON = errors.New("cannot unmarshal into nil HiddenJSON")

// HiddenJSON holds a raw JSON value that must not show in printed or logged text.
// Formatting it with fmt or logging it with slog shows [secret], while JSON
// encoding keeps its bytes so the server receives the value as sent.
//
// Logging a whole struct with slog's JSON handler encodes fields with
// MarshalJSON, so a struct holding HiddenJSON should implement LogValue too.
type HiddenJSON []byte

// Format writes the mask for every verb of fmt.
func (HiddenJSON) Format(state fmt.State, _ rune) { _, _ = io.WriteString(state, hidden) }

// String returns the mask.
func (HiddenJSON) String() string { return hidden }

// GoString returns the mask.
func (HiddenJSON) GoString() string { return hidden }

// LogValue returns the mask for slog.
func (HiddenJSON) LogValue() slog.Value { return slog.StringValue(hidden) }

// MarshalText returns the mask for text encodings.
func (HiddenJSON) MarshalText() ([]byte, error) { return []byte(hidden), nil }

// MarshalJSON encodes the raw JSON bytes so the server receives the value as sent.
func (h HiddenJSON) MarshalJSON() ([]byte, error) {
	if len(h) == 0 {
		return []byte("null"), nil
	}

	return h, nil
}

// UnmarshalJSON stores a copy of the raw JSON bytes.
func (h *HiddenJSON) UnmarshalJSON(data []byte) error {
	if h == nil {
		return errNilHiddenJSON
	}

	*h = append((*h)[:0], data...)

	return nil
}
