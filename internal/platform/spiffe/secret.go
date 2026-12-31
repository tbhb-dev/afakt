// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package spiffe

import (
	"crypto"
	"fmt"
	"io"
	"log/slog"
)

// mask is what prints in the place of a secret.
const mask = "[secret]"

// Secret is a text that never prints, such as a token, a worker's statement, or a
// certificate request. fmt, slog and JSON show [secret], and only Reveal gives it out.
type Secret struct{ value *string } // A pointer, so that fmt shows an address where it can't call Format.

// NewSecret returns a secret with this value.
func NewSecret(value string) Secret { return Secret{value: &value} }

// Reveal returns the value, or "" for the zero value.
func (s Secret) Reveal() string {
	if s.value == nil {
		return ""
	}

	return *s.value
}

// Format writes the mask for every verb of fmt.
func (Secret) Format(state fmt.State, _ rune) { _, _ = io.WriteString(state, mask) }

// String returns the mask.
func (Secret) String() string { return mask }

// LogValue returns the mask.
func (Secret) LogValue() slog.Value { return slog.StringValue(mask) }

// MarshalText returns the mask, also for JSON.
func (Secret) MarshalText() ([]byte, error) { return []byte(mask), nil }

// Key is a private key for ECDSA with P-256. It's masked as a [Secret] is.
type Key struct{ private func() crypto.PrivateKey } // A function, which fmt can't look into.

// NewKey returns a key that holds this private key.
func NewKey(private crypto.PrivateKey) Key {
	return Key{private: func() crypto.PrivateKey { return private }}
}

// Reveal returns the private key, or nil for the zero value.
func (k Key) Reveal() crypto.PrivateKey {
	if k.private == nil {
		return nil
	}

	return k.private()
}

// Format writes the mask for every verb of fmt.
func (Key) Format(state fmt.State, _ rune) { _, _ = io.WriteString(state, mask) }

// String returns the mask.
func (Key) String() string { return mask }

// LogValue returns the mask.
func (Key) LogValue() slog.Value { return slog.StringValue(mask) }

// MarshalText returns the mask, also for JSON.
func (Key) MarshalText() ([]byte, error) { return []byte(mask), nil }
