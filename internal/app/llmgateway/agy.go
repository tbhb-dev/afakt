// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package llmgateway

import (
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"time"

	"go.tbhb.dev/afakt/internal/app/secrets"
	"go.tbhb.dev/afakt/internal/domain/llmprofile"
)

const (
	agyHost         = "daily-cloudcode-pa.googleapis.com"
	agyUserInfoHost = "www.googleapis.com"
	agyUserInfoPath = "/oauth2/v2/userinfo"
)

// hostOf returns the fixed host for the request. For agy, only the exact raw path
// /oauth2/v2/userinfo (before any decoding or cleaning) goes to www.googleapis.com.
func hostOf(provider llmprofile.Provider, target string) string {
	if provider == llmprofile.Agy {
		if path, _, _ := strings.Cut(target, "?"); path == agyUserInfoPath {
			return agyUserInfoHost
		}
	}

	return providerHosts[provider]
}

// agyCredential reads the access token and expiry from agy's antigravity-oauth-token.
// Every failure returns secret-needs-rotation without quoting the value.
func agyCredential(profile llmprofile.Ref, value string) (Credential, error) {
	var file struct {
		Token struct {
			AccessToken  string    `json:"access_token"`  //nolint:tagliatelle // agy's name.
			RefreshToken string    `json:"refresh_token"` //nolint:tagliatelle // agy's name.
			Expiry       time.Time `json:"expiry"`
		} `json:"token"`
	}

	if json.Unmarshal([]byte(value), &file) != nil ||
		!visibleASCII(file.Token.AccessToken) ||
		!visibleASCII(file.Token.RefreshToken) ||
		file.Token.Expiry.IsZero() {
		return Credential{}, unresolved(profile, secrets.ErrUnusable)
	}

	return Credential{
		Token: file.Token.AccessToken, AccountID: "", ExpiresAt: file.Token.Expiry,
	}, nil
}

func visibleASCII(text string) bool {
	for index := range len(text) {
		if text[index] < '!' || text[index] > '~' {
			return false
		}
	}

	return text != ""
}

// checkExpiry refuses an access token at or after its expiry time.
func checkExpiry(profile llmprofile.Ref, expiresAt time.Time) *RefusalError {
	if expiresAt.IsZero() || time.Now().Before(expiresAt) {
		return nil
	}

	return finalRefusal(http.StatusForbidden, "sign-in-expired",
		"LLM profile "+profile.String()+": its sign-in expired, and afakt can't renew it yet. "+
			"Create a new profile with a new sign-in")
}

func checkDispatch(profile llmprofile.Ref, expiresAt time.Time, left time.Duration) *RefusalError {
	if left <= 0 {
		return refused(os.ErrDeadlineExceeded)
	}

	return checkExpiry(profile, expiresAt)
}
