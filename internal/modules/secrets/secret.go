// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package secrets

import (
	"encoding/json/v2"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"time"

	"go.tbhb.dev/afakt/internal/platform/typeid"
)

const idPrefix = "secret"

// NewID creates a secret TypeID over a UUIDv7 of the supplied time and random bytes.
func NewID(now time.Time, random [10]byte) string { return typeid.New(idPrefix, now, random) }

// State says whether a secret's value can be used.
type State string

// Secret states. Deleted is final.
const (
	Ready         State = "ready"
	Unchecked     State = "unchecked" // Nothing has checked or used the value yet.
	NeedsRotation State = "needs-rotation"
	Missing       State = "missing" // The store has no value for the record.
	Deleted       State = "deleted"
)

// Expiry says how sure afakt is about the time when a person has to act.
type Expiry string

// Expiry confidences. Only the first two come with a time.
const (
	ExpiryExact     Expiry = "exact"
	ExpiryEstimated Expiry = "estimated"
	ExpiryUnknown   Expiry = "unknown"
	ExpiryNone      Expiry = "none"
)

// Value describes one version of a secret's value, without the value.
type Value struct {
	Version   uint64
	State     State
	ExpiresAt time.Time
	Expiry    Expiry
}

// Secret is the record of a secret. Revision grows with every change to it.
// Times that haven't happened are zero.
type Secret struct {
	Value

	ID, ProjectID, Name  string
	Type                 Type
	StateReason          string // An error code.
	Revision             uint64
	CreatedAt, RotatedAt time.Time
}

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

// Bytes holds bytes that are secret. It formats, logs, and encodes as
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

// Code names why a call of a provider failed.
type Code string

// The codes that a command shows.
const (
	ValueInvalid Code = "value-invalid"
	ValueRefused Code = "value-refused"
	CheckFailed  Code = "check-failed"
	ToolMissing  Code = "tool-missing"
	ToolUntested Code = "tool-untested"
	ToolFailed   Code = "tool-failed"
	Timeout      Code = "timeout"
	Cancelled    Code = "cancelled"
	Internal     Code = "internal-error"
)

// SignInUnusable means that a vendor's tool saved a new sign-in that afakt can't use, so
// the saved one has probably ended. No command shows it: the server logs it.
const SignInUnusable Code = "sign-in-unusable"

// StoreCapabilities describes what a store does with its items.
type StoreCapabilities struct {
	// MayPrompt says that a call can open a window and wait for a person.
	MayPrompt bool
	// MaxBytes is the size of the largest value, or zero without a known limit.
	MaxBytes int
}
