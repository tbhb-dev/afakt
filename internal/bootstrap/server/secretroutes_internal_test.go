// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package server

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/inbound/httpapi"
	"go.tbhb.dev/afakt/internal/adapter/outbound/secretstore/secretstoretest"
	"go.tbhb.dev/afakt/internal/app/secrets"
	"go.tbhb.dev/afakt/internal/domain/secret"
)

const routeValue = "made-up-value-5e02"

// caller asks over one network and address, and returns the status and the body.
func caller(t *testing.T, network, address string) func(path string) (int, string) {
	t.Helper()

	var (
		dialer    net.Dialer
		transport http.Transport
	)

	transport.DialContext = func(ctx context.Context, _, _ string) (net.Conn, error) {
		return dialer.DialContext(ctx, network, address)
	}
	t.Cleanup(transport.CloseIdleConnections)

	return func(path string) (int, string) {
		t.Helper()

		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://localhost"+path, nil)
		requireOK(t, err)

		resp, err := transport.RoundTrip(req)
		if err != nil {
			t.Fatal(err)

			return 0, ""
		}

		defer func() { _ = resp.Body.Close() }()

		body, err := io.ReadAll(resp.Body)
		requireOK(t, err)

		return resp.StatusCode, string(body)
	}
}

func TestSecretRoutes(t *testing.T) {
	t.Setenv("TMPDIR", "/tmp") // Keeps the socket path short.

	store, err := openStore(t.Context(), "")
	requireOK(t, err)
	t.Cleanup(func() { _ = store.Close() })

	var (
		logs bytes.Buffer
		lock fakeLock
	)

	addresses := make(chan string, 2)
	log := slog.New(listenerLog{slog.NewTextHandler(&logs, nil), addresses})
	service := secrets.New(store, secretstoretest.NewFake(0), store, &lock, log, defaultDeployment)

	var record secret.Secret

	record.ProjectID, record.Type = "project_01kc000000e008000000000001", secret.AnthropicAPIKey
	record.Expiry = secret.ExpiryUnknown
	ids := map[string]string{}

	for _, name := range []string{"second", "gone", "first"} {
		record.Name = name
		created, err := service.Create(t.Context(), "tester", record, []byte(routeValue))
		requireOK(t, err)

		ids[name] = created.ID
	}

	gone, err := store.ReadSecret(t.Context(), ids["gone"])
	requireOK(t, err)
	requireOK(t, store.SetSecretState(t.Context(), gone, secret.Deleted, ""))

	cfg := listenerConfig("127.0.0.1", filepath.Join(t.TempDir(), "api.sock"))
	ctx, stop := context.WithCancel(t.Context())
	done := make(chan error, 1)

	go func() { done <- serve(ctx, log, cfg, nil, nil, service) }()

	t.Cleanup(func() {
		stop()
		requireOK(t, <-done)
	})

	var tcp string

	for range 2 {
		select {
		case address := <-addresses:
			if address != cfg.Server.Socket {
				tcp = address
			}
		case <-time.After(5 * time.Second):
			t.Fatal("no listeners")
		}
	}

	// Another user's connection to a socket gets nothing either.
	mux := http.NewServeMux()
	httpapi.RegisterSecrets(mux, log, service, os.Geteuid()+1)

	var lc net.ListenConfig

	otherSocket := filepath.Join(t.TempDir(), "other.sock")
	listener, err := lc.Listen(ctx, "unix", otherSocket)
	requireOK(t, err)

	go func() { _ = httpapi.ServeListener(ctx, log, listener, mux, nil) }()

	var answers strings.Builder

	expect := func(send func(string) (int, string), path string, status int, want ...string) {
		t.Helper()

		got, body := send("/api/v1/secrets" + path)
		answers.WriteString(body)

		for _, part := range want {
			if got != status || !strings.Contains(body, part) {
				t.Errorf("GET %q: got %d %s, want %d with %q", path, got, body, status, part)
			}
		}
	}

	unix := caller(t, "unix", cfg.Server.Socket)
	for _, refused := range []func(string) (int, string){
		caller(t, "tcp", tcp), caller(t, "unix", otherSocket),
	} {
		expect(refused, "", http.StatusForbidden, "not-allowed")
		expect(refused, "/"+ids["first"], http.StatusForbidden, "not-allowed")
	}

	expect(unix, "", http.StatusOK, `{"secrets":[{`, `"name":"first"`, `"name":"second"`)
	expect(unix, "/"+ids["first"], http.StatusOK, `"name":"first"`, `"state":"unchecked"`, `"revision":1`)
	expect(unix, "/nonsense", http.StatusNotFound, "secret-not-found")
	expect(unix, "/"+secret.NewID(time.Now()), http.StatusNotFound, "secret-not-found")
	expect(unix, "/"+ids["gone"], http.StatusNotFound, "secret-not-found")

	_, list := unix("/api/v1/secrets")
	if strings.Index(list, `"first"`) > strings.Index(list, `"second"`) || strings.Contains(list, "gone") {
		t.Errorf("list = %s", list)
	}

	requireOK(t, store.Close())
	expect(unix, "", http.StatusInternalServerError, "internal-error")

	if strings.Contains(answers.String()+logs.String(), routeValue) {
		t.Errorf("the value left the server: %s %s", &answers, &logs)
	}
}
