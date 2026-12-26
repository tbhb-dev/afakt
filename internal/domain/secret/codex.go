// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package secret

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
)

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
	if json.Unmarshal(trimmed, &prov) != nil || prov == nil ||
		!codexFieldOK(prov, "issuer", "", "https://auth.openai.com", "https://auth.openai.com/") ||
		!codexFieldOK(prov, "client_id", "", "app_EMoamEEZ73f0CkXaXp7hrann") {
		return errCodexOrigin
	}

	return nil
}

func codexFieldOK(fields map[string]json.RawMessage, key string, allowed ...string) bool {
	raw, ok := fields[key]
	if !ok {
		return true
	}

	trimmed := bytes.TrimSpace(raw)

	var val string

	return len(trimmed) > 0 && trimmed[0] == '"' &&
		json.Unmarshal(trimmed, &val) == nil && slices.Contains(allowed, val)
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
