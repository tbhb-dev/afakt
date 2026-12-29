// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package webhook_test

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/adapter/inbound/webhook"
	"go.tbhb.dev/afakt/internal/domain/secret"
)

const key = "test"

func sign(payload string) string {
	mac := hmac.New(sha256.New, []byte(key))
	_, _ = mac.Write([]byte(payload))

	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

func keyOf(text string) secret.Bytes { return secret.NewBytes([]byte(text)) }

func TestGitHub(t *testing.T) {
	t.Parallel()

	const pushEvent = "push"

	const (
		commit = "0123456789abcdef0123456789abcdef01234567"
		body   = `{"ref":"refs/heads/trunk","after":"` + commit + `",` +
			`"repository":{"full_name":"org/project","default_branch":"trunk"}}`
	)

	other := strings.Replace(body, "heads/trunk", "heads/main", 1)

	for _, testCase := range []struct {
		name, key, event, payload, signature string
		status, want                         int
	}{
		{"valid", key, pushEvent, body, sign(body), http.StatusAccepted, 1},
		{"tampered", key, pushEvent, body, sign(other), http.StatusUnauthorized, 0},
		{"missing", key, pushEvent, body, "", http.StatusUnauthorized, 0},
		{"unconfigured", "", pushEvent, body, sign(body), http.StatusUnauthorized, 0},
		{"other branch", key, pushEvent, other, sign(other), http.StatusNoContent, 0},
		{"other event", key, "ping", body, sign(body), http.StatusNoContent, 0},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			calls := 0
			handler := webhook.GitHub(keyOf(testCase.key), func(repo, sha string) {
				calls++

				if repo != "org/project" || sha != commit {
					t.Errorf("unexpected push %q %q", repo, sha)
				}
			})
			req := httptest.NewRequestWithContext(
				t.Context(),
				http.MethodPost,
				"/webhooks/github",
				strings.NewReader(testCase.payload),
			)
			req.Header.Set("X-Github-Event", testCase.event)

			if testCase.signature != "" {
				req.Header.Set("X-Hub-Signature-256", testCase.signature)
			}

			rec := httptest.NewRecorder()
			handler(rec, req)

			if rec.Code != testCase.status || calls != testCase.want {
				t.Errorf(
					"got status %d and %d calls, want %d and %d",
					rec.Code,
					calls,
					testCase.status,
					testCase.want,
				)
			}
		})
	}
}
