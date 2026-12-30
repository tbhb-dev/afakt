// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package webhook_test

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/adapter/inbound/webhook"
	"go.tbhb.dev/afakt/internal/domain/event"
)

func TestWebhookSecretFile(t *testing.T) {
	t.Parallel()

	const key = "signing-key"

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

			err := os.WriteFile(path, []byte(testCase.contents), 0o600)
			if err != nil {
				t.Fatal(err)
			}

			secret, err := webhook.ReadSecret(path)
			if err != nil {
				t.Fatal(err)
			}

			if got := fmt.Sprintf("%v %#v", secret, secret); got != "[secret] [secret]" {
				t.Errorf("printed %q, want only the mask", got)
			}

			mac := hmac.New(sha256.New, []byte(testCase.key))
			_, _ = mac.Write([]byte(payload))

			req := httptest.NewRequestWithContext(
				t.Context(), http.MethodPost, "/webhooks/github", strings.NewReader(payload),
			)
			req.Header.Set("X-Github-Event", "pull_request")
			req.Header.Set("X-Github-Delivery", "72d3162e")
			req.Header.Set("X-Hub-Signature-256", "sha256="+hex.EncodeToString(mac.Sum(nil)))

			resp := httptest.NewRecorder()
			webhook.GitHub(slog.New(slog.DiscardHandler), secret,
				func(context.Context, event.External) error { return nil })(resp, req)

			if resp.Code != http.StatusAccepted {
				t.Errorf("webhook status %d, want %d", resp.Code, http.StatusAccepted)
			}
		})
	}
}

// With no file there's no key, and every request is refused. A file that can't be read
// is an error that names the setting and keeps the contents out.
func TestWebhookSecretMissing(t *testing.T) {
	t.Parallel()

	secret, err := webhook.ReadSecret("")
	if err != nil || secret.Reveal() != nil {
		t.Fatalf("no path gives %q, %v, want no key and no error", secret.Reveal(), err)
	}

	_, err = webhook.ReadSecret(t.TempDir()) // A folder can't be read as a file.
	if err == nil || !strings.Contains(err.Error(), "AFAKT_WEBHOOKS_GITHUB_SECRET_FILE") {
		t.Fatalf("unreadable path gives %v, want an error that names the setting", err)
	}
}
