// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package auth

import (
	"fmt"
	"log/slog"
)

// The answer to a new token has the string to paste, which is a secret. fmt and slog
// show [secret] for it. The fields stay plain text, for who gives the string to the
// person.

const mask = "[secret]"

// Format writes the token without its string, for every verb of fmt.
func (t NewAuthToken) Format(state fmt.State, _ rune) {
	_, _ = fmt.Fprintf(state, "{Id:%q ExpiresAt:%q Token:%s}", t.Id, t.ExpiresAt, mask)
}

// LogValue returns the token without its string. Without it, slog's JSON handler would
// encode the string.
func (t NewAuthToken) LogValue() slog.Value {
	return slog.GroupValue(slog.String("id", t.Id), slog.String("expiresAt", t.ExpiresAt),
		slog.String("token", mask))
}

// Format writes the answer's status alone for every verb of fmt, because the raw body
// has the string.
func (r CreateAuthTokenResponse) Format(state fmt.State, _ rune) {
	_, _ = fmt.Fprintf(state, "{Status:%q Body:%s}", r.Status(), mask)
}

// LogValue returns the answer's status alone.
func (r CreateAuthTokenResponse) LogValue() slog.Value {
	return slog.GroupValue(slog.String("status", r.Status()), slog.String("body", mask))
}
