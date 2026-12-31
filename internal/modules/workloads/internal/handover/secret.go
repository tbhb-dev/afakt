// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package handover

import (
	"fmt"
	"io"
	"log/slog"
)

// mask is what prints in the place of a secret.
const mask = "[secret]"

// Token is the value of a credential. fmt, slog and JSON show [mask] in its place, and only Reveal gives it out.
type Token struct{ value *string } // A pointer, so that fmt shows an address where it can't call Format.

// NewToken returns a token with this value.
func NewToken(value string) Token { return Token{value: &value} }

// Reveal returns the value.
func (t Token) Reveal() string {
	if t.value == nil {
		return ""
	}

	return *t.value
}

// Format writes the mask for every verb of fmt.
func (Token) Format(state fmt.State, _ rune) { _, _ = io.WriteString(state, mask) }

// String returns the mask.
func (Token) String() string { return mask }

// LogValue returns the mask.
func (Token) LogValue() slog.Value { return slog.StringValue(mask) }

// MarshalText returns the mask.
func (Token) MarshalText() ([]byte, error) { return []byte(mask), nil }

// Key is a private key, in the DER of PKCS #8. It's masked as a [Token] is.
type Key struct{ der *string } // Not *[]byte: fmt follows that for a verb that doesn't fit.

// NewKey returns a key with these bytes.
func NewKey(der []byte) Key {
	held := string(der)

	return Key{der: &held}
}

// Reveal returns the bytes.
func (k Key) Reveal() []byte {
	if k.der == nil {
		return nil
	}

	return []byte(*k.der)
}

// Format writes the mask for every verb of fmt.
func (Key) Format(state fmt.State, _ rune) { _, _ = io.WriteString(state, mask) }

// String returns the mask.
func (Key) String() string { return mask }

// LogValue returns the mask.
func (Key) LogValue() slog.Value { return slog.StringValue(mask) }

// MarshalText returns the mask.
func (Key) MarshalText() ([]byte, error) { return []byte(mask), nil }
