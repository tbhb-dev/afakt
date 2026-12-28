// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package port

import (
	"fmt"
	"io"
	"log/slog"
	"time"
)

// SecretResult is a new value and what the provider knows about it.
type SecretResult struct {
	Value   SecretValue
	Account SecretAccount
	// Expires and AccessExpires are when the value and its access token end.
	// Zero means that the provider doesn't know a time.
	Expires, AccessExpires time.Time
}

// SecretAccount is who a secret belongs to, as far as its type can tell.
type SecretAccount struct {
	Name string
	// Expires is the end date reported by the vendor, or zero if unknown.
	Expires time.Time
}

// SecretValue holds the value of a secret. It formats, logs, and encodes as
// [secret]. Only Reveal returns the bytes.
type SecretValue struct {
	// A function, because fmt prints what a pointer or a slice field holds.
	reveal func() []byte
}

const redacted = "[secret]"

// NewSecretValue holds a copy of data.
func NewSecretValue(data []byte) SecretValue {
	kept := append([]byte(nil), data...)

	return SecretValue{reveal: func() []byte { return append([]byte(nil), kept...) }}
}

// Reveal returns a copy of the bytes.
func (v SecretValue) Reveal() []byte {
	if v.reveal == nil {
		return nil
	}

	return v.reveal()
}

// Format covers every verb of fmt.
func (SecretValue) Format(state fmt.State, _ rune) { _, _ = io.WriteString(state, redacted) }

// String implements fmt.Stringer.
func (SecretValue) String() string { return redacted }

// MarshalText covers encoding/json and other text encodings.
func (SecretValue) MarshalText() ([]byte, error) { return []byte(redacted), nil }

// LogValue implements slog.LogValuer.
func (SecretValue) LogValue() slog.Value { return slog.StringValue(redacted) }
