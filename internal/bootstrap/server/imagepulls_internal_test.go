// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package server

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/inbound/httpapi"
	"go.tbhb.dev/afakt/internal/adapter/outbound/secretstore/secretstoretest"
	"go.tbhb.dev/afakt/internal/adapter/outbound/serverfiles"
	"go.tbhb.dev/afakt/internal/adapter/outbound/store/sqlite"
	"go.tbhb.dev/afakt/internal/adapter/outbound/temporalserver"
	"go.tbhb.dev/afakt/internal/app/secrets"
	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/secret"
)

func serveImagePulls(
	t *testing.T, log *slog.Logger, addresses <-chan string,
	service *secrets.Service, pull port.ImagePuller,
) (func(string, string) (int, string), func()) {
	t.Helper()

	cfg := listenerConfig("127.0.0.1", filepath.Join(t.TempDir(), "api.sock"))
	cfg.Folders.Cache = t.TempDir()
	ctx, stop := context.WithCancel(context.WithoutCancel(t.Context()))
	done := make(chan error, 1)

	go func() {
		done <- serve(ctx, log, cfg, httpapi.Checks{}, nil, service,
			new(secrets.Creator), nil, new(httpapi.Requests), serverfiles.New(nil), pull,
			temporalserver.AgentStarter{Client: nil})
	}()

	finish := sync.OnceFunc(func() { stop(); requireOK(t, <-done) })
	t.Cleanup(finish)

	for range 2 {
		<-addresses
	}

	return caller(t, "unix", cfg.Server.Socket), finish
}

func TestImagePullRoute(t *testing.T) { //nolint:funlen // Keep one server for all pull checks.
	t.Setenv("TMPDIR", "/tmp")

	const digest = "sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

	const route, reqBody = "POST /api/v1/image-pulls", `{"reference":"latest"}`

	token := "ghp_" + strings.Repeat("Z", 36)
	encoded := base64.StdEncoding.EncodeToString([]byte(token))
	basic := base64.StdEncoding.EncodeToString([]byte("tbhb-agent:" + token))
	leaked := fmt.Errorf("%s %s %s ?sig=1 vendor: %w", token, encoded, basic, errors.ErrUnsupported)

	store, _, err := sqlite.Folder{State: "", Log: nil}.Open(t.Context())
	requireOK(t, err)
	t.Cleanup(func() { _ = store.Close() })

	var (
		logs       bytes.Buffer
		pullErr    error
		wantAudits int
		gotToken   string
		addresses  = make(chan string, 2)
		log        = slog.New(listenerLog{slog.NewTextHandler(&logs, nil), addresses})
		values     = secretstoretest.NewFake(0)
		service    = secrets.New(store, values, store, &fakeLock{nil}, log, deploymentOf(t, store))
		record     secret.Secret
	)

	record.ProjectID, record.Name = defaultProject, "images"
	record.Type, record.State = secret.GitHubPackagesToken, secret.Ready
	record.Expiry, record.ExpiresAt = secret.ExpiryExact, time.Now().Add(24*time.Hour)
	created, err := service.Create(t.Context(), "tester", record, []byte(token))
	requireOK(t, err)

	pull := func(ctx context.Context, val port.SecretValue, _, _ string) (string, error) {
		query := secret.AuditQuery{SecretID: created.ID, From: time.Time{}, Until: time.Time{}}
		entries, readErr := store.ReadSecretAudit(ctx, query)
		requireOK(t, readErr)

		checkImageGrants(t, entries, wantAudits)

		gotToken = string(val.Reveal())

		return digest, pullErr
	}

	send, finish := serveImagePulls(t, log, addresses, service, pull)
	wantAudits = 1
	status, okBody := send(route, reqBody)

	if status != http.StatusOK || !strings.Contains(okBody, digest) || gotToken != token {
		t.Fatalf("got %d %s", status, okBody)
	}

	pullErr, wantAudits = leaked, 2
	_, errBody := send(route, reqBody)

	values.Fail(leaked)

	_, storeBody := send(route, reqBody)

	finish()

	all := okBody + errBody + storeBody + logs.String()
	for _, needle := range []string{token, encoded, basic, "?sig=1", "vendor"} {
		if strings.Contains(all, needle) {
			t.Errorf("leaked %q in %s", needle, all)
		}
	}

	sendNone, _ := serveImagePulls(t, log, addresses, nil, nil)
	if status, resp := sendNone(route, reqBody); status != http.StatusNotFound {
		t.Fatalf("without puller: got %d %s, want 404", status, resp)
	}
}

func checkImageGrants(t *testing.T, entries []secret.AuditRecord, want int) {
	t.Helper()

	granted := 0

	for _, entry := range entries {
		if entry.Event == secret.Granted && entry.Part == secret.ImageRegistry &&
			entry.Purpose == secret.ImagePull {
			granted++
		}
	}

	if granted != want {
		t.Errorf("audit entries before pull = %d, want %d", granted, want)
	}
}
