// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package secret_test

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/domain/secret"
)

const (
	accountMarker = "synthetic-account-marker"
	otherMarker   = "synthetic-unused-token-marker"
	codexExpiry   = 1893456000
	modeField     = "auth_mode"
	tokensField   = "tokens"
	accessField   = "tokens.access_token"
	refreshField  = "tokens.refresh_token"
	accountField  = "tokens.account_id"
	expiryField   = "tokens.access_token.exp"
)

func jwt(claims string) string {
	return "e30." + base64.RawURLEncoding.EncodeToString([]byte(claims)) + ".dGVzdA"
}

func codexFile(token string) string {
	return fmt.Sprintf(
		`{"auth_mode":"chatgpt","tokens":{"access_token":%q,"account_id":%q,"refresh_token":%q}}`,
		token, accountMarker, otherMarker,
	)
}

func TestParseCodexLogin(t *testing.T) {
	t.Parallel()

	validJWT := jwt(fmt.Sprintf(`{"exp":%d}`, codexExpiry))

	access, account, expiry, err := secret.ParseCodexLogin([]byte(codexFile(validJWT)))
	wantExpiry := time.Unix(codexExpiry, 0).UTC()

	if err != nil || access != validJWT || account != accountMarker || expiry != wantExpiry {
		t.Fatal("valid sign-in did not return the expected credentials and UTC expiry")
	}
}

func TestRejectCodexLogin(t *testing.T) {
	t.Parallel()

	validJWT := jwt(fmt.Sprintf(`{"exp":%d}`, codexExpiry))
	valid := codexFile(validJWT)

	for _, test := range []struct{ name, raw, field string }{
		{"broken JSON", `{"` + otherMarker, "auth.json"},
		{"null file", `null`, "auth.json"},
		{"missing mode", strings.Replace(valid, `"auth_mode":"chatgpt",`, "", 1), modeField},
		{"wrong mode", strings.Replace(valid, `"chatgpt"`, `"`+otherMarker+`"`, 1), modeField},
		{"mode type", `{"auth_mode":["` + otherMarker + `"]}`, modeField},
		{"missing tokens", `{"auth_mode":"chatgpt"}`, tokensField},
		{"tokens type", `{"auth_mode":"chatgpt","tokens":"` + otherMarker + `"}`, tokensField},
		{"null tokens", `{"auth_mode":"chatgpt","tokens":null}`, tokensField},
		{"missing access", strings.Replace(valid, `"access_token":"`+validJWT+`",`, "", 1), accessField},
		{"access type", strings.Replace(valid, `"`+validJWT+`"`, `["`+otherMarker+`"]`, 1), accessField},
		{"wrong access", codexFile(otherMarker), accessField},
		{"bad encoding", codexFile("e30.a.dGVzdA"), accessField},
		{"bad claims", codexFile(jwt(otherMarker)), accessField},
		{"null claims", codexFile(jwt("null")), accessField},
		{"missing refresh", strings.Replace(valid, `,"refresh_token":"`+otherMarker+`"`, "", 1), refreshField},
		{"refresh type", strings.Replace(valid, `"`+otherMarker+`"`, `false`, 1), refreshField},
		{"missing account", strings.Replace(valid, `"account_id":"`+accountMarker+`",`, "", 1), accountField},
		{"account type", strings.Replace(valid, `"`+accountMarker+`"`, `["`+accountMarker+`"]`, 1), accountField},
		{"blank account", strings.Replace(valid, accountMarker, " ", 1), accountField},
		{"account control", strings.Replace(valid, accountMarker, accountMarker+`\u0000`, 1), accountField},
		{"missing exp", codexFile(jwt(`{}`)), expiryField},
		{"exp type", codexFile(jwt(`{"exp":"` + otherMarker + `"}`)), expiryField},
		{"null exp", codexFile(jwt(`{"exp":null}`)), expiryField},
		{"huge exp", codexFile(jwt(`{"exp":253402300800}`)), expiryField},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			access, account, expiry, err := secret.ParseCodexLogin([]byte(test.raw))
			if access != "" || account != "" || !expiry.IsZero() || err == nil {
				t.Fatal("invalid sign-in yielded credentials or no error")
			}

			message := err.Error()
			leaked := strings.Contains(message, otherMarker) ||
				strings.Contains(message, accountMarker) || strings.Contains(message, validJWT)

			if !strings.HasPrefix(message, test.field+" must ") || leaked {
				t.Fatal("error did not name only the expected field and requirement")
			}
		})
	}
}

func FuzzParseCodexLogin(f *testing.F) {
	f.Fuzz(func(t *testing.T, raw string) {
		access, account, expiry, err := secret.ParseCodexLogin([]byte(raw))
		if err != nil {
			if access != "" || account != "" || !expiry.IsZero() {
				t.Fatal("rejected sign-in yielded a credential")
			}

			switch err.Error() {
			case "auth.json must be a JSON object", "auth_mode must be chatgpt",
				"tokens must be an object", "tokens.access_token must be a JWT",
				refreshField + " must be a nonempty string",
				"tokens.account_id must be a nonempty string without controls",
				"tokens.access_token.exp must be a Unix timestamp in seconds":
			default:
				t.Fatal("parser error was outside the fixed set")
			}

			return
		}

		if !codexMatches(raw, access, account) || expiry.IsZero() {
			t.Fatal("parser accepted a sign-in without its original credentials and expiry")
		}
	})
}

func codexMatches(raw, access, account string) bool {
	var (
		wire, tokens            map[string]json.RawMessage
		wantAccess, wantAccount string
	)

	return json.Unmarshal([]byte(raw), &wire) == nil &&
		json.Unmarshal(wire[tokensField], &tokens) == nil &&
		json.Unmarshal(tokens["access_token"], &wantAccess) == nil && access == wantAccess &&
		json.Unmarshal(tokens["account_id"], &wantAccount) == nil && account == wantAccount
}
