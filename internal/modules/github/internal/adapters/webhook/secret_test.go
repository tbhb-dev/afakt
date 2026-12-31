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

	"go.tbhb.dev/afakt/internal/modules/github"
	"go.tbhb.dev/afakt/internal/modules/github/internal/adapters/webhook"
	security "go.tbhb.dev/afakt/internal/modules/github/internal/webhook"
)

func TestWebhookSecretFile(t *testing.T) {
	t.Parallel()

	key := strings.Repeat("sign", 8) // 32 bytes.

	// Each key has 32 bytes or more after the last line break is gone.
	for _, testCase := range []struct{ name, contents, key string }{
		{"plain", key, key},
		{"LF", key + "\n", key},
		{"CRLF", key + "\r\n", key},
		{"one break", key + "\n\r\n", key + "\n"},
		{"spaces", " " + key + " \n", " " + key + " "},
		{"bare CR", key + "\r", key + "\r"},
		{"32 with the CR", key[1:] + "\r", key[1:] + "\r"},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			path := filepath.Join(t.TempDir(), "webhook-secret")

			err := os.WriteFile(path, []byte(testCase.contents), 0o600)
			if err != nil {
				t.Fatal(err)
			}

			secret, err := security.ReadSecret(path)
			if err != nil {
				t.Fatal(err)
			}

			if got := string(secret()); got != testCase.key {
				t.Errorf("the key is %q, want %q", got, testCase.key)
			}

			checkUnprinted(t, testCase.key, struct{ key func() []byte }{secret}, secret,
				webhook.Receiver(slog.New(slog.DiscardHandler), secret, nil))

			mac := hmac.New(sha256.New, []byte(testCase.key))
			_, _ = mac.Write([]byte(payload))

			req := httptest.NewRequestWithContext(
				t.Context(), http.MethodPost, "/webhooks/github", strings.NewReader(payload),
			)
			req.Header.Set("X-Github-Event", "pull_request")
			req.Header.Set("X-Github-Delivery", "72d3162e")
			req.Header.Set("X-Hub-Signature-256", "sha256="+hex.EncodeToString(mac.Sum(nil)))

			resp := httptest.NewRecorder()
			webhook.Receiver(slog.New(slog.DiscardHandler), secret,
				func(context.Context, github.Webhook) error { return nil })(resp, req)

			if resp.Code != http.StatusAccepted {
				t.Errorf("webhook status %d, want %d", resp.Code, http.StatusAccepted)
			}
		})
	}
}

// A secret of fewer than 32 bytes is refused, and the error says nothing of its contents.
func TestWebhookSecretShort(t *testing.T) {
	t.Parallel()

	short := strings.Repeat("s", 31)

	for name, contents := range map[string]string{
		"empty": "", "a line break": "\n", "31 bytes": short,
		"31 bytes and a line feed": short + "\n", "31 bytes, CR and LF": short + "\r\n",
	} {
		path := filepath.Join(t.TempDir(), "webhook-secret")

		err := os.WriteFile(path, []byte(contents), 0o600)
		if err != nil {
			t.Fatal(err)
		}

		secret, err := security.ReadSecret(path)
		if secret != nil || err == nil || err.Error() !=
			"AFAKT_NEXT_WEBHOOKS_GITHUB_SECRET_FILE: the secret has fewer than 32 bytes" {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// With no file there's no key, and every request is refused. A file that can't be read
// is an error that names the setting and keeps the contents out.
func TestWebhookSecretMissing(t *testing.T) {
	t.Parallel()

	secret, err := security.ReadSecret("")
	if err != nil || secret() != nil {
		t.Fatalf("no path gives %v, want no key and no error", err)
	}

	_, err = security.ReadSecret(t.TempDir()) // A folder can't be read as a file.
	if err == nil || !strings.Contains(err.Error(), "AFAKT_NEXT_WEBHOOKS_GITHUB_SECRET_FILE") {
		t.Fatalf("unreadable path gives %v, want an error that names the setting", err)
	}
}

// checkUnprinted formats each value, and fails if the key's bytes are in the result, as
// text, in hexadecimal, or as numbers.
func checkUnprinted(t *testing.T, key string, values ...any) {
	t.Helper()

	numbers := strings.Trim(fmt.Sprintf("%d", []byte(key)), "[]")
	forms := []string{key, fmt.Sprintf("%x", key), numbers}

	for _, value := range values {
		printed := fmt.Sprintf("%v %+v %#v %s %q %x", value, value, value, value, value, value)
		for _, form := range forms {
			if strings.Contains(printed, form) {
				t.Errorf("%T prints the key: %s", value, printed)
			}
		}
	}
}
