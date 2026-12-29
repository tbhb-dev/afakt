// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package secret

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"time"
)

// AgySignIn is what afakt reads from the file of agy's sign-in. It prints, logs, and encodes
// as [secret]. Only the verb %p shows the fields, because fmt calls no method for it.
type AgySignIn struct {
	AccessToken, RefreshToken string
	Expiry                    time.Time
}

// Due reports whether an access token that ends at end has less than four minutes left.
// agy and Codex themselves start renewing when less than five minutes remain.
func Due(end, now time.Time) bool { return end.Sub(now) < 4*time.Minute }

// ErrInvalidSignIn is the only error of ParseAgySignIn, because the error of a JSON decoder
// can quote the value.
var ErrInvalidSignIn = errors.New("invalid sign-in")

// ParseAgySignIn reads agy's file antigravity-oauth-token-unified, which says "unified": true.
// Both tokens have only visible ASCII, so neither can split the line of a header.
func ParseAgySignIn(value []byte) (AgySignIn, error) {
	//nolint:tagliatelle // Antigravity writes its sign-in file with these names.
	var file struct {
		Token struct {
			AccessToken  string    `json:"access_token"`
			RefreshToken string    `json:"refresh_token"`
			Expiry       time.Time `json:"expiry"`
		} `json:"token"`
		Unified bool `json:"unified"`
	}

	err := json.Unmarshal(value, &file)
	token := file.Token

	if err != nil || !file.Unified || !visible(token.AccessToken) ||
		!visible(token.RefreshToken) || token.Expiry.IsZero() {
		return AgySignIn{}, ErrInvalidSignIn
	}

	return AgySignIn{token.AccessToken, token.RefreshToken, token.Expiry}, nil
}

func visible(token string) bool {
	return token != "" && !strings.ContainsFunc(token, func(char rune) bool {
		return char <= ' ' || char > '~'
	})
}

const redacted = "[secret]"

// Format covers the verbs of fmt.
func (AgySignIn) Format(state fmt.State, _ rune) { _, _ = io.WriteString(state, redacted) }

// MarshalText covers encoding/json and other text encodings.
func (AgySignIn) MarshalText() ([]byte, error) { return []byte(redacted), nil }

// LogValue implements slog.LogValuer.
func (AgySignIn) LogValue() slog.Value { return slog.StringValue(redacted) }
