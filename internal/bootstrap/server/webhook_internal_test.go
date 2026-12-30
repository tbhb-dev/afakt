// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package server

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"io"
	"log/slog"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/outbound/secretstore/secretstoretest"
	"go.tbhb.dev/afakt/internal/adapter/outbound/store/sqlite"
	"go.tbhb.dev/afakt/internal/config"
	"go.tbhb.dev/afakt/internal/domain/secret"
)

// lockedItems is a store that opens, and gives out no value. A read waits for unlock, as
// for a person at a prompt.
type lockedItems struct {
	*secretstoretest.Fake

	unlock chan struct{}
}

func (l lockedItems) Get(context.Context, string) ([]byte, error) {
	<-l.unlock

	return nil, secret.ErrSecretStoreLocked
}

// auditEvents returns what the audit log of the server in state has.
func auditEvents(t *testing.T, state string) []secret.Event {
	t.Helper()

	store, _, err := sqlite.Folder{State: state, Log: nil}.Open(t.Context())
	requireOK(t, err)

	records, err := store.ReadSecretAudit(t.Context(), secret.AuditQuery{
		SecretID: "", From: time.Time{}, Until: time.Time{},
	})
	requireOK(t, err)
	requireOK(t, store.Close())

	events := make([]secret.Event, len(records))
	for index, record := range records {
		events[index] = record.Event
	}

	slices.Sort(events)

	return events
}

// A secret from the API reaches the receiver without a restart, and is there after one. A
// newer one replaces it. Only a create and a start cause grants, and no request does.
func TestWebhookSecretFromStore(t *testing.T) {
	t.Parallel()

	var logs bytes.Buffer

	state, values := stateFolder(t), secretstoretest.NewFake(0)
	cfg := listenerConfig("127.0.0.1", "")
	cfg.Folders.Store = state
	handler := slog.NewTextHandler(&logs, nil)

	var hooks string

	deliverSigned := func(key string) int {
		return deliver(t, hooks, "d", pullRequest, sign(key, pullRequest))
	}
	expect := func(step, key string, want int) {
		t.Helper()

		if got := deliverSigned(key); got != want {
			t.Error(step, got, "want", want)
		}
	}

	_, hooks, send, stop := serve(t, cfg, handler, values)
	expect("without a secret", webhookKey, http.StatusUnauthorized)

	short := webhookKey[1:]
	for _, value := range []string{short, short + "\n", webhookKey + "\n", " " + webhookKey} {
		status, answer := send(createRoute, webhookSecret("first", value))
		if status != http.StatusUnprocessableEntity || strings.Contains(answer, short) {
			t.Errorf("%q: %d %s", value, status, answer)
		}
	}

	var record struct{ ID string }

	requireOK(t, json.Unmarshal([]byte(createWebhookSecret(t, send, "first", webhookKey)), &record))
	expect("after the create", webhookKey, http.StatusAccepted)

	status, answer := send("POST /api/v1/llm-profiles",
		`{"provider":"anthropic-api","name":"hooks","secretID":"`+record.ID+`"}`)
	if status < http.StatusBadRequest {
		t.Error("an LLM profile took the secret:", status, answer)
	}

	newer := webhookKey + "-newer"
	createWebhookSecret(t, send, "second", newer)
	expect("the older secret", webhookKey, http.StatusUnauthorized)
	expect("the newer secret", newer, http.StatusAccepted)
	stop()

	_, hooks, _, stop = serve(t, cfg, handler, values)

	// The read at start doesn't hold up the start.
	for end := time.Now().Add(time.Minute); deliverSigned(newer) != http.StatusAccepted; {
		if time.Now().After(end) {
			t.Fatal("no secret after the restart")
		}

		time.Sleep(10 * time.Millisecond)
	}

	for range 50 {
		expect("unsigned", "guess", http.StatusUnauthorized)

		if got := deliver(t, hooks, "d", pullRequest, ""); got != http.StatusUnauthorized {
			t.Error("without a signature:", got)
		}
	}

	stop()
	checkLockedStart(t, cfg, values, newer)

	// Without the listener, nothing reads the secret.
	send, last := startSignIns(t, &logs, state, values, nil, noProvider())
	createWebhookSecret(t, send, "third", webhookKey+"-third")
	requireOK(t, last())

	// Three creates, and grants after two of them and at two starts.
	want := []secret.Event{"created", "created", "created", "granted", "granted", "granted", "granted"}
	if got := auditEvents(t, state); !slices.Equal(got, want) {
		t.Error("audit entries:", got)
	}

	if strings.Contains(logs.String(), short) {
		t.Error("the log has a secret:", &logs)
	}
}

// signalLog says when the receiver has no secret.
type signalLog struct {
	slog.Handler

	seen chan struct{}
}

func (l signalLog) Handle(_ context.Context, record slog.Record) error {
	if strings.HasPrefix(record.Message, "the webhook receiver has no secret") {
		l.seen <- struct{}{} // A second report would block the server, and fail the test.
	}

	return nil
}

// The server starts while the read at start waits, and a grant that fails leaves it
// running, with a listener that answers 401.
func checkLockedStart(
	t *testing.T, cfg config.Config, values *secretstoretest.Fake, key string,
) {
	t.Helper()

	cfg.Server.Socket = filepath.Join(socketFolder(t), "s")
	seen, locked := make(chan struct{}, 1), make(chan struct{})
	log := signalLog{slog.NewTextHandler(io.Discard, nil), seen}
	_, hooks, send, stop := serve(t, cfg, log, lockedItems{values, locked})
	signed := sign(key, pullRequest)
	waiting := deliver(t, hooks, "d", pullRequest, signed)

	close(locked)
	<-seen

	failed := deliver(t, hooks, "d", pullRequest, signed)
	status, _ := send("GET /api/v1/secrets", "")

	if waiting != http.StatusUnauthorized || failed != http.StatusUnauthorized ||
		status != http.StatusOK {
		t.Error("with a locked store:", waiting, failed, status)
	}

	stop()
}
