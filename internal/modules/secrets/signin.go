// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package secrets

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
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

var codexJWT = regexp.MustCompile(`^[A-Za-z0-9_-]+\.([A-Za-z0-9_-]+)\.[A-Za-z0-9_-]+$`)

var (
	errCodexJSON    = errors.New("auth.json must be a JSON object")
	errCodexMode    = errors.New("auth_mode must be chatgpt")
	errCodexTokens  = errors.New("tokens must be an object")
	errCodexAccess  = errors.New("tokens.access_token must be a JWT")
	errCodexRefresh = errors.New("tokens.refresh_token must be a nonempty string")
	errCodexID      = errors.New("tokens.id_token must be a nonempty string")
	errCodexAccount = errors.New("tokens.account_id must be a nonempty string without controls")
	errCodexExpiry  = errors.New("tokens.access_token.exp must be a Unix timestamp in seconds")
	errCodexOrigin  = errors.New("tokens.oauth_provenance must be absent, null, " +
		"or an object with the OpenAI issuer and client ID")
)

// ParseCodexLogin reads the access token, account ID, and expiry from a Codex
// auth.json. It reads the JWT claims for expiry metadata only. The caller must
// check expiry before using the credential, and ChatGPT authenticates the token.
func ParseCodexLogin(raw []byte) (string, string, time.Time, error) {
	var fields, tokens map[string]json.RawMessage

	err := json.Unmarshal(raw, &fields)
	if err != nil || fields == nil {
		return "", "", time.Time{}, errCodexJSON
	}

	if codexString(fields["auth_mode"]) != "chatgpt" {
		return "", "", time.Time{}, errCodexMode
	}

	err = json.Unmarshal(fields["tokens"], &tokens)
	if err != nil || tokens == nil {
		return "", "", time.Time{}, errCodexTokens
	}

	err = codexExtraChecks(tokens)
	if err != nil {
		return "", "", time.Time{}, err
	}

	accountID := codexString(tokens["account_id"])
	if strings.TrimSpace(accountID) == "" || strings.ContainsFunc(accountID, unicode.IsControl) {
		return "", "", time.Time{}, errCodexAccount
	}

	accessToken := codexString(tokens["access_token"])

	expiry, err := codexExpiry(accessToken)
	if err != nil {
		return "", "", time.Time{}, err
	}

	return accessToken, accountID, expiry, nil
}

func codexExtraChecks(tokens map[string]json.RawMessage) error {
	if strings.TrimSpace(codexString(tokens["refresh_token"])) == "" {
		return errCodexRefresh
	}

	if strings.TrimSpace(codexString(tokens["id_token"])) == "" {
		return errCodexID
	}

	trimmed := bytes.TrimSpace(tokens["oauth_provenance"])
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return nil
	}

	var prov map[string]json.RawMessage
	if json.Unmarshal(trimmed, &prov) != nil ||
		!codexFieldOK(prov, "issuer", "", "https://auth.openai.com", "https://auth.openai.com/") ||
		!codexFieldOK(prov, "client_id", "", "app_EMoamEEZ73f0CkXaXp7hrann") {
		return errCodexOrigin
	}

	return nil
}

func codexFieldOK(fields map[string]json.RawMessage, key string, allowed ...string) bool {
	raw, ok := fields[key]
	if !ok {
		return false // Codex can't load an object without it.
	}

	trimmed := bytes.TrimSpace(raw)

	return trimmed[0] == '"' && slices.Contains(allowed, codexString(trimmed))
}

func codexString(raw json.RawMessage) string {
	var value string

	err := json.Unmarshal(raw, &value)
	if err != nil {
		return ""
	}

	return value
}

func codexExpiry(token string) (time.Time, error) {
	parts := codexJWT.FindStringSubmatch(token)
	if parts == nil {
		return time.Time{}, errCodexAccess
	}

	raw, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return time.Time{}, errCodexAccess
	}

	var payload map[string]json.RawMessage

	err = json.Unmarshal(raw, &payload)
	if err != nil || payload == nil {
		return time.Time{}, errCodexAccess
	}

	const lastUnixSecond = 253402300799 // The last second that fits in RFC 3339.

	var seconds int64

	err = json.Unmarshal(payload["exp"], &seconds)
	if err != nil || seconds <= 0 || seconds > lastUnixSecond {
		return time.Time{}, errCodexExpiry
	}

	return time.Unix(seconds, 0).UTC(), nil
}
