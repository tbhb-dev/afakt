// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package server

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/adapter/inbound/webhook"
)

func TestWebhookSecretFile(t *testing.T) {
	t.Parallel()

	const key = "signing-key"

	const body = `{"ref":"refs/heads/main","after":"0123456789abcdef0123456789abcdef01234567",` +
		`"repository":{"full_name":"org/project","default_branch":"main"}}`

	for _, testCase := range []struct{ name, contents, key string }{
		{"plain", key, key},
		{"LF", key + "\n", key},
		{"CRLF", key + "\r\n", key},
		{"one break", "test\n\r\n", "test\n"},
		{"spaces", " test \n", " test "},
		{"bare CR", "test\r", "test\r"},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			path := filepath.Join(t.TempDir(), "webhook-secret")
			requireOK(t, os.WriteFile(path, []byte(testCase.contents), 0o600))
			secret, err := readWebhookSecret(path)
			requireOK(t, err)

			mac := hmac.New(sha256.New, []byte(testCase.key))
			_, _ = mac.Write([]byte(body))

			req := httptest.NewRequestWithContext(
				t.Context(), http.MethodPost, "/webhooks/github", strings.NewReader(body),
			)
			req.Header.Set("X-Github-Event", "push")
			req.Header.Set("X-Hub-Signature-256", "sha256="+hex.EncodeToString(mac.Sum(nil)))

			resp := httptest.NewRecorder()
			webhook.GitHub(secret, func(string, string) {})(resp, req)

			if resp.Code != http.StatusAccepted {
				t.Errorf("webhook status %d, want %d", resp.Code, http.StatusAccepted)
			}
		})
	}
}
