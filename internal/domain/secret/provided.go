// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package secret

import (
	"fmt"
	"io"
	"log/slog"
	"slices"
	"strings"
	"time"
)

// Result is new data and what the provider knows about it.
type Result struct {
	Data    Data
	Account Account
	// Expires and AccessExpires are when the secret and its access token end.
	// Zero means that the provider doesn't know a time.
	Expires, AccessExpires time.Time
}

// Account is who a secret belongs to, as far as its type can tell.
type Account struct {
	Name string
	// Expires is the end date reported by the vendor, or zero if unknown.
	Expires time.Time
}

// Bytes holds a secret text, such as one field of a secret's data. It formats, logs, and encodes as
// [secret]. Only Reveal returns the bytes.
type Bytes struct {
	// A function, because fmt prints what a pointer or a slice field holds.
	reveal func() []byte
}

// NewBytes holds a copy of data.
func NewBytes(data []byte) Bytes {
	kept := append([]byte(nil), data...)

	return Bytes{reveal: func() []byte { return append([]byte(nil), kept...) }}
}

// Reveal returns a copy of the bytes.
func (v Bytes) Reveal() []byte {
	if v.reveal == nil {
		return nil
	}

	return v.reveal()
}

// Without returns the value without the characters in drop, which are ASCII.
func (v Bytes) Without(drop string) Bytes {
	return NewBytes(slices.DeleteFunc(v.Reveal(), func(char byte) bool {
		return strings.IndexByte(drop, char) >= 0
	}))
}

// Format covers every verb of fmt.
func (Bytes) Format(state fmt.State, _ rune) { _, _ = io.WriteString(state, redacted) }

// String implements fmt.Stringer.
func (Bytes) String() string { return redacted }

// MarshalText covers encoding/json and other text encodings.
func (Bytes) MarshalText() ([]byte, error) { return []byte(redacted), nil }

// LogValue implements slog.LogValuer.
func (Bytes) LogValue() slog.Value { return slog.StringValue(redacted) }
