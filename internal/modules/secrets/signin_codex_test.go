// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package secrets_test

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/secrets"
)

const (
	accountMarker, otherMarker   = "synthetic-account-marker", "synthetic-unused-token-marker"
	codexExpiry                  = 1893456000
	modeField, tokensField       = "auth_mode", "tokens"
	accessField, refreshField    = "tokens.access_token", "tokens.refresh_token"
	idField, accountField        = "tokens.id_token", "tokens.account_id"
	expiryField, provenanceField = "tokens.access_token.exp", "tokens.oauth_provenance"
	openaiIssuer, openaiClientID = "https://auth.openai.com", "app_EMoamEEZ73f0CkXaXp7hrann"
)

func jwt(claims string) string {
	return "e30." + base64.RawURLEncoding.EncodeToString([]byte(claims)) + ".dGVzdA"
}

func codexFile(token string) string {
	return fmt.Sprintf(
		`{"auth_mode":"chatgpt","tokens":{"access_token":%q,`+
			`"account_id":%q,"refresh_token":%q,"id_token":%q}}`,
		token, accountMarker, otherMarker, otherMarker,
	)
}

func withProv(raw, val string) string {
	return strings.Replace(raw, `"tokens":{`, `"tokens":{"oauth_provenance":`+val+`,`, 1)
}

func TestParseCodexLogin(t *testing.T) {
	t.Parallel()

	validJWT := jwt(fmt.Sprintf(`{"exp":%d}`, codexExpiry))
	valid, wantExpiry := codexFile(validJWT), time.Unix(codexExpiry, 0).UTC()

	for _, raw := range []string{
		valid, withProv(valid, `null`),
		withProv(valid, `{"issuer":"","client_id":""}`),
		withProv(valid, fmt.Sprintf(`{"issuer":%q,"client_id":%q}`, openaiIssuer, openaiClientID)),
		withProv(valid, fmt.Sprintf(`{"issuer":%q,"client_id":"","extra":true}`, openaiIssuer+"/")),
	} {
		access, account, expiry, err := secrets.ParseCodexLogin([]byte(raw))
		if err != nil || access != validJWT || account != accountMarker || expiry != wantExpiry {
			t.Fatalf("%s: unexpected result: %v", raw, err)
		}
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
		{"missing refresh", strings.Replace(valid, `"refresh_token":"`+otherMarker+`",`, "", 1), refreshField},
		{"refresh type", strings.Replace(valid, `"`+otherMarker+`","id_token"`, `false,"id_token"`, 1), refreshField},
		{"missing id", strings.Replace(valid, `,"id_token":"`+otherMarker+`"`, "", 1), idField},
		{"blank id", strings.Replace(valid, `"id_token":"`+otherMarker+`"`, `"id_token":" "`, 1), idField},
		{"id type", strings.Replace(valid, `"id_token":"`+otherMarker+`"`, `"id_token":false`, 1), idField},
		{"missing account", strings.Replace(valid, `"account_id":"`+accountMarker+`",`, "", 1), accountField},
		{"account type", strings.Replace(valid, `"`+accountMarker+`"`, `["`+accountMarker+`"]`, 1), accountField},
		{"blank account", strings.Replace(valid, accountMarker, " ", 1), accountField},
		{"account control", strings.Replace(valid, accountMarker, accountMarker+`\u0000`, 1), accountField},
		{"missing exp", codexFile(jwt(`{}`)), expiryField},
		{"exp type", codexFile(jwt(`{"exp":"` + otherMarker + `"}`)), expiryField},
		{"null exp", codexFile(jwt(`{"exp":null}`)), expiryField},
		{"huge exp", codexFile(jwt(`{"exp":253402300800}`)), expiryField},
		{"prov string", withProv(valid, `"`+otherMarker+`"`), provenanceField},
		{"prov array", withProv(valid, `[]`), provenanceField},
		{"prov empty", withProv(valid, `{}`), provenanceField},
		{"issuer alone", withProv(valid, `{"issuer":""}`), provenanceField},
		{"client alone", withProv(valid, `{"client_id":""}`), provenanceField},
		{"issuer null", withProv(valid, `{"issuer":null}`), provenanceField},
		{"issuer host", withProv(valid, `{"issuer":"https://evil.invalid"}`), provenanceField},
		{"issuer path", withProv(valid, `{"issuer":"`+openaiIssuer+`/x"}`), provenanceField},
		{"issuer type", withProv(valid, `{"issuer":1}`), provenanceField},
		{"client null", withProv(valid, `{"client_id":null}`), provenanceField},
		{"client wrong", withProv(valid, `{"client_id":"`+otherMarker+`"}`), provenanceField},
	} {
		access, account, expiry, err := secrets.ParseCodexLogin([]byte(test.raw))
		if access != "" || account != "" || !expiry.IsZero() || err == nil {
			t.Fatalf("%s: invalid sign-in yielded credentials or no error", test.name)
		}

		msg := err.Error()
		if !strings.HasPrefix(msg, test.field+" must ") || strings.Contains(msg, otherMarker) ||
			strings.Contains(msg, accountMarker) || strings.Contains(msg, validJWT) {
			t.Fatalf("%s: error did not name only the expected field and requirement", test.name)
		}
	}
}

func FuzzParseCodexLogin(f *testing.F) {
	f.Fuzz(func(t *testing.T, raw string) {
		access, account, expiry, err := secrets.ParseCodexLogin([]byte(raw))
		if err != nil {
			if access != "" || account != "" || !expiry.IsZero() {
				t.Fatal("rejected sign-in yielded a credential")
			}

			switch err.Error() {
			case "auth.json must be a JSON object", "auth_mode must be chatgpt",
				"tokens must be an object", "tokens.access_token must be a JWT",
				refreshField + " must be a nonempty string",
				idField + " must be a nonempty string",
				"tokens.account_id must be a nonempty string without controls",
				"tokens.access_token.exp must be a Unix timestamp in seconds",
				provenanceField + " must be absent, null, or an object with the OpenAI issuer and client ID":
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
	var wire, tokens map[string]json.RawMessage

	var wantAccess, wantAccount string

	return json.Unmarshal([]byte(raw), &wire) == nil &&
		json.Unmarshal(wire[tokensField], &tokens) == nil &&
		json.Unmarshal(tokens["access_token"], &wantAccess) == nil && access == wantAccess &&
		json.Unmarshal(tokens["account_id"], &wantAccount) == nil && account == wantAccount
}
