// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package port

import (
	"fmt"
	"io"
	"log/slog"
	"time"
)

// SecretQuestion asks a person for one answer.
type SecretQuestion struct {
	Prompt string
	Hidden bool
	// File asks for the whole content of a file, as from standard input.
	File bool
	// Choices are the only answers to pick from, if there are any.
	Choices []string
}

// SecretOptions are what a person chose for a new secret.
type SecretOptions struct {
	// Browser says that the server's machine can open a browser.
	Browser bool
}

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

// SecretCode names why a call of a provider failed.
type SecretCode string

// The codes that a command shows.
const (
	SecretValueInvalid SecretCode = "value-invalid"
	SecretValueRefused SecretCode = "value-refused"
	SecretCheckFailed  SecretCode = "check-failed"
	SecretToolMissing  SecretCode = "tool-missing"
	SecretToolUntested SecretCode = "tool-untested"
	SecretToolFailed   SecretCode = "tool-failed"
	SecretTimeout      SecretCode = "timeout"
	SecretCancelled    SecretCode = "cancelled"
	SecretInternal     SecretCode = "internal-error"
)

// SecretError is the only error of a call of a provider.
type SecretError struct {
	Code SecretCode
	// Detail is in afakt's own words. It never holds a value, or text from a
	// vendor or its tool.
	Detail string
	// Granted says that the vendor had already granted access, so it may still
	// list a sign-in that afakt didn't keep.
	Granted bool
}

func (e *SecretError) Error() string {
	if e.Detail == "" {
		return string(e.Code)
	}

	return string(e.Code) + ": " + e.Detail
}
