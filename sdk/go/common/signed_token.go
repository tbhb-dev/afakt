// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package common

import (
	"fmt"
	"io"
	"log/slog"
)

// SignedToken is a signed token of an identity. fmt and slog show [secret] for it,
// while JSON encoding keeps it, so that the other end receives it.
//
// Logging a whole struct with slog's JSON handler encodes its fields as JSON, so a
// struct that holds a SignedToken has to implement LogValue too.
type SignedToken string

// Format writes the mask for every verb of fmt.
func (SignedToken) Format(state fmt.State, _ rune) { _, _ = io.WriteString(state, hidden) }

// String returns the mask.
func (SignedToken) String() string { return hidden }

// GoString returns the mask.
func (SignedToken) GoString() string { return hidden }

// LogValue returns the mask for slog.
func (SignedToken) LogValue() slog.Value { return slog.StringValue(hidden) }
