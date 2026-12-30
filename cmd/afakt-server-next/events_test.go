// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nats-io/nats.go/jetstream"

	"go.tbhb.dev/afakt/internal/platform/database/databasetest"
	"go.tbhb.dev/afakt/internal/platform/events/nats"
)

const testWebhookKey = "a-webhook-key-for-this-test-only"

func TestServerReceivesGitHubWebhook(t *testing.T) {
	t.Setenv("TMPDIR", "/tmp")

	dir := t.TempDir()
	config := writeEventFixture(t, dir, "config.toml", `
[worker]
reserved_cpus = 2

[github]
webhook_address = "127.0.0.1"
webhook_port = 0
`)
	key := writeEventFixture(t, dir, "webhook-key", testWebhookKey)
	lookup := envLookup(map[string]string{
		"AFAKT_NEXT_CONFIG":  config,
		webhookSecretFileEnv: key,
	})
	reader, bus := startEventServer(t, dir, lookup)
	address := awaitAddress(t, reader, "", "listening for webhooks")
	sendGitHubWebhook(t, address)

	stream := eventStream(t, <-bus, "AFAKT_EXTERNAL_EVENTS")
	if stream == nil {
		t.Fatal("external event stream is missing")

		return
	}

	if got := stream.CachedInfo().State.Msgs; got != 1 {
		t.Fatalf("external stream contains %d events, want one", got)
	}

	message, err := stream.GetMsg(t.Context(), 1)
	if err != nil || message == nil {
		t.Fatalf("read external event: %v", err)

		return
	}

	if message.Subject != "afakt.external.github.1296269.pull" ||
		!strings.Contains(string(message.Data), `"id":"github:72d3162e"`) {
		t.Errorf("unexpected external event on %s: %s", message.Subject, message.Data)
	}
}

func TestServerRelaysOutbox(t *testing.T) {
	t.Setenv("TMPDIR", "/tmp")

	dir := t.TempDir()
	reader, bus := startEventServer(t, dir, emptyEnv)
	awaitHealthAddress(t, reader)

	const (
		id       = "01906ab0-8200-7000-8000-000000000001"
		subject  = "afakt.events.server.project.relay-test"
		document = `{"id":"` + id + `"}`
		insert   = `INSERT INTO outbox_messages (id, subject, event_document) VALUES (?, ?, ?)`
	)

	db := databasetest.OpenSQL(t, "sqlite", filepath.Join(dir, "server.db")+"?_pragma=busy_timeout(5000)")

	_, err := db.ExecContext(t.Context(), insert, id, subject, document)
	if err != nil {
		t.Fatalf("put event in the outbox: %v", err)
	}

	stream := eventStream(t, <-bus, "AFAKT_EVENTS")
	if stream == nil {
		t.Fatal("outbox event stream is missing")

		return
	}

	message := awaitSubject(t, stream, subject)
	if got := string(message.Data); got != document || message.Header.Get(jetstream.MsgIDHeader) != id {
		t.Errorf("unexpected outbox event on %s: %s (%v)", subject, got, message.Header)
	}
}

func startEventServer(
	t *testing.T, dir string, lookup func(string) (string, bool),
) (*io.PipeReader, <-chan nats.Bus) {
	t.Helper()

	mods := defaultModules()
	bus := make(chan nats.Bus, 1)
	mods.register = func(deps moduleDeps) (moduleHooks, error) {
		bus <- deps.bus

		return registerModules(deps)
	}

	ctx, cancel := context.WithCancel(t.Context())
	reader, done := launchTestServer(ctx, dir, mods, lookup)
	t.Cleanup(func() {
		cancel()

		if exit := <-done; exit != 0 {
			t.Errorf("server exit = %d", exit)
		}
	})

	return reader, bus
}

func writeEventFixture(t *testing.T, dir, name, text string) string {
	t.Helper()

	path := filepath.Join(dir, name)

	err := os.WriteFile(path, []byte(text), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	return path
}

func sendGitHubWebhook(t *testing.T, address string) {
	t.Helper()

	const payload = `{"number":42,"repository":{"id":1296269},"pull_request":{"head":` +
		`{"sha":"6dcb09b5b57875f334f61aebed695e2e4193db5e"}}}`

	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost,
		"http://"+address+"/webhooks/github", strings.NewReader(payload))
	if err != nil || req == nil {
		t.Fatalf("create webhook request: %v", err)

		return
	}

	mac := hmac.New(sha256.New, []byte(testWebhookKey))
	_, _ = mac.Write([]byte(payload))
	req.Header.Set("X-Hub-Signature-256", "sha256="+hex.EncodeToString(mac.Sum(nil)))
	req.Header.Set("X-Github-Event", "pull_request")
	req.Header.Set("X-Github-Delivery", "72d3162e")

	response, err := tcpClient().Do(req)
	if err != nil || response == nil {
		t.Fatalf("post signed webhook: %v", err)

		return
	}
	defer func() { _ = response.Body.Close() }()

	if response.StatusCode != http.StatusAccepted {
		t.Fatalf("post signed webhook = %d, want 202", response.StatusCode)
	}
}

func eventStream(t *testing.T, bus nats.Bus, name string) jetstream.Stream {
	t.Helper()

	client, err := bus.JetStream()
	if err != nil {
		t.Fatal(err)
	}

	stream, err := client.Stream(t.Context(), name)
	if err != nil {
		t.Fatalf("read stream %s: %v", name, err)

		return nil
	}

	return stream
}

func awaitSubject(t *testing.T, stream jetstream.Stream, subject string) *jetstream.RawStreamMsg {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()

	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()

	for {
		message, err := stream.GetLastMsgForSubject(ctx, subject)
		if err == nil {
			return message
		}

		if !errors.Is(err, jetstream.ErrMsgNotFound) {
			t.Fatalf("look for %s in the stream: %v", subject, err)
		}

		select {
		case <-ticker.C:
		case <-ctx.Done():
			t.Fatalf("event on %s did not reach the stream: %v", subject, ctx.Err())
		}
	}
}
