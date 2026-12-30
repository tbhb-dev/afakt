// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package server

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/outbound/secretstore/secretstoretest"
	"go.tbhb.dev/afakt/internal/adapter/outbound/store/sqlite"
	"go.tbhb.dev/afakt/internal/config"
	"go.tbhb.dev/afakt/internal/domain/secret"
)

// sign returns the header with which key signs body.
func sign(key, body string) string {
	mac := hmac.New(sha256.New, []byte(key))
	_, _ = mac.Write([]byte(body))

	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

// createWebhookSecret stores value as a webhook's secret.
func createWebhookSecret(t *testing.T, send sender, name, value string) {
	t.Helper()

	status, record := send(createRoute, `{"name":"`+name+
		`","type":"github-webhook-secret","data":{"secret":"`+value+`"}}`)
	if status != http.StatusCreated {
		t.Fatal("create:", status, record)
	}
}

// addWebhookSecrets gives a server without a secret an older one, and then a newer one.
func addWebhookSecrets(t *testing.T, hooks string, send sender) {
	t.Helper()

	refused := func(key string) {
		if deliver(t, hooks, "early", pullRequest, sign(key, pullRequest)) != 401 {
			t.Error("accepted a webhook signed with", key)
		}
	}

	refused(webhookKey) // The server has no secret yet.
	createWebhookSecret(t, send, "older", webhookKey+"-older")
	createWebhookSecret(t, send, "hooks", webhookKey)
	refused(webhookKey + "-older")
}

// checkWebhookRestarts expects the secret after a restart, no grant for a request, none
// without the listener, and a server that goes on when the store gives out no value.
func checkWebhookRestarts(t *testing.T, cfg config.Config, values *secretstoretest.Fake) {
	t.Helper()

	_, hooks, _, stop := serve(t, cfg, slog.Default().Handler(), values)
	sent := func(key string) int {
		return deliver(t, hooks, "again", pullRequest, sign(key, pullRequest))
	}

	for end := time.Now().Add(time.Minute); sent(webhookKey) != 202; time.Sleep(time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("no secret after the restart")
		}
	}

	for range 50 {
		if sent("guess") != 401 || deliver(t, hooks, "again", pullRequest, "") != 401 {
			t.Error("a request that the secret didn't sign got in")
		}
	}

	stop()

	send, end := startSignIns(t, new(bytes.Buffer), cfg.Folders.Store, values, nil, noProvider())
	createWebhookSecret(t, send, "unheard", webhookKey)
	requireOK(t, end())

	// One grant after each of the two creates, and one at the restart.
	if count := grants(t, cfg.Folders.Store); count != 3 {
		t.Error("grants:", count)
	}

	values.FailAfter(1, secret.ErrSecretStoreLocked) // The start lists, and reads nothing.

	_, hooks, send, stop = serve(t, cfg, slog.Default().Handler(), values)
	defer stop()

	if status, _ := send("GET /api/v1/secrets", ""); status != 200 || sent(webhookKey) != 401 {
		t.Error("with a locked store:", status)
	}
}

// grants returns how many grants the audit log of the server in state has.
func grants(t *testing.T, state string) int {
	t.Helper()

	store, _, err := sqlite.Folder{State: state, Log: nil}.Open(t.Context())
	requireOK(t, err)

	var everything secret.AuditQuery

	records, err := store.ReadSecretAudit(t.Context(), everything)
	requireOK(t, errors.Join(err, store.Close()))

	return len(slices.DeleteFunc(records, func(record secret.AuditRecord) bool {
		return record.Event != secret.Granted
	}))
}
