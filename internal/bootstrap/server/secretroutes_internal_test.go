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
	"regexp"
	"strings"
	"testing"
	"time"

	"go.temporal.io/sdk/client"

	"go.tbhb.dev/afakt/internal/adapter/inbound/httpapi"
	"go.tbhb.dev/afakt/internal/adapter/inbound/webhook"
	"go.tbhb.dev/afakt/internal/adapter/outbound/secretstore/secretstoretest"
	"go.tbhb.dev/afakt/internal/adapter/outbound/serverfiles"
	"go.tbhb.dev/afakt/internal/adapter/outbound/store/sqlite"
	"go.tbhb.dev/afakt/internal/app/llmprofiles"
	"go.tbhb.dev/afakt/internal/app/secrets"
	"go.tbhb.dev/afakt/internal/domain/secret"
	"go.tbhb.dev/afakt/internal/support/idbytes"
)

const routeValue = "made-up-value-5e02"

// caller sends a body to a method and a path over one network and address, and returns
// the status and the answer.
func caller(t *testing.T, network, address string) func(target, sent string) (int, string) {
	t.Helper()

	send := taggedCaller(t, network, address)

	return func(target, sent string) (int, string) {
		t.Helper()

		status, _, body := send(target, "", sent)

		return status, body
	}
}

// taggedCaller is caller with a tag for If-Match, unless it's empty. It also returns the
// tag of the answer.
func taggedCaller(
	t *testing.T, network, address string,
) func(target, tag, sent string) (int, string, string) {
	t.Helper()

	var (
		dialer    net.Dialer
		transport http.Transport
	)

	transport.DialContext = func(ctx context.Context, _, _ string) (net.Conn, error) {
		return dialer.DialContext(ctx, network, address)
	}
	t.Cleanup(transport.CloseIdleConnections)

	return func(target, tag, sent string) (int, string, string) {
		t.Helper()

		method, path, _ := strings.Cut(target, " ")
		req, err := http.NewRequestWithContext(
			t.Context(), method, "http://localhost"+path, strings.NewReader(sent),
		)
		requireOK(t, err)

		if tag != "" {
			req.Header.Set("If-Match", tag)
		}

		resp, err := transport.RoundTrip(req)
		if err != nil {
			t.Fatal(err)

			return 0, "", ""
		}

		defer func() { _ = resp.Body.Close() }()

		body, err := io.ReadAll(resp.Body)
		requireOK(t, err)

		return resp.StatusCode, resp.Header.Get("ETag"), string(body)
	}
}

func TestSecretRoutes(t *testing.T) {
	t.Setenv("TMPDIR", "/tmp") // Keeps the socket path short.

	store, _, err := sqlite.Folder{State: "", Log: nil}.Open(t.Context())
	requireOK(t, err)
	t.Cleanup(func() { _ = store.Close() })

	var logs bytes.Buffer

	addresses := make(chan string, 2)
	log := slog.New(listenerLog{slog.NewTextHandler(&logs, nil), addresses})
	values, lock := secretstoretest.NewFake(0), &fakeLock{nil}
	service := secrets.New(store, values, store, lock, log, deploymentOf(t, store))

	ids := createSecrets(t, service, "second", "gone", "first")
	gone, err := store.ReadSecret(t.Context(), ids["gone"])
	requireOK(t, err)
	requireOK(t, store.SetSecretState(t.Context(), gone, secret.Deleted, ""))

	socket := filepath.Join(t.TempDir(), "api.sock")
	tcp := serveSecrets(t, log, addresses, socket, service, nil)

	otherSocket := serveOtherUser(t, log, service)

	var answers strings.Builder

	expect := func(send func(string, string) (int, string), path string, status int, want ...string) {
		t.Helper()

		got, body := send("GET /api/v1/secrets"+path, "")
		answers.WriteString(body)

		for _, part := range want {
			if got != status || !strings.Contains(body, part) {
				t.Errorf("GET %q: got %d %s, want %d with %q", path, got, body, status, part)
			}
		}
	}

	unix := caller(t, "unix", socket)
	for _, refused := range []func(string, string) (int, string){
		caller(t, "tcp", tcp), caller(t, "unix", otherSocket),
	} {
		expect(refused, "", http.StatusForbidden, "not-allowed")
		expect(refused, "/"+ids["first"], http.StatusForbidden, "not-allowed")
	}

	expect(unix, "", http.StatusOK, `{"secrets":[{`, `"name":"first"`, `"name":"second"`)
	expect(unix, "/"+ids["first"], http.StatusOK,
		`"name":"first"`, `"state":"unchecked"`, `"revision":1`)
	expect(unix, "/nonsense", http.StatusNotFound, "secret-not-found")

	unknown := secret.NewID(time.Now(), idbytes.New())
	expect(unix, "/"+unknown, http.StatusNotFound, "secret-not-found")
	expect(unix, "/"+ids["gone"], http.StatusNotFound, "secret-not-found")

	requireOK(t, store.Close())
	expect(unix, "", http.StatusInternalServerError, "internal-error")

	if strings.Contains(answers.String()+logs.String(), routeValue) {
		t.Errorf("the value left the server: %s %s", &answers, &logs)
	}
}

// createSecrets stores one secret for each name, and returns their IDs.
func createSecrets(t *testing.T, service *secrets.Service, names ...string) map[string]string {
	t.Helper()

	var record secret.Secret

	record.ProjectID, record.Type = "project_01kc000000e008000000000001", secret.ClaudeCodeOAuthToken
	record.Expiry = secret.ExpiryUnknown
	ids := map[string]string{}

	for _, name := range names {
		record.Name = name
		created, err := service.Create(t.Context(), "tester", record, []byte(routeValue))
		requireOK(t, err)

		ids[name] = created.ID
	}

	return ids
}

// serveOtherUser serves the routes on a socket as if another user ran the server.
func serveOtherUser(t *testing.T, log *slog.Logger, service *secrets.Service) string {
	t.Helper()

	mux := http.NewServeMux()
	httpapi.RegisterSecrets(mux, log, service, os.Geteuid()+1)

	var lc net.ListenConfig

	socket := filepath.Join(t.TempDir(), "other.sock")
	listener, err := lc.Listen(t.Context(), "unix", socket)
	requireOK(t, err)

	go func() { _ = httpapi.ServeListener(t.Context(), log, listener, mux, nil) }()

	return socket
}

// serveSecrets runs the server's listeners until the test ends, and returns the
// TCP address. The socket can be empty.
func serveSecrets(
	t *testing.T, log *slog.Logger, addresses <-chan string,
	socket string, service *secrets.Service, profiles *llmprofiles.Service,
) string {
	t.Helper()

	cfg := listenerConfig("127.0.0.1", socket)
	ctx, stop := context.WithCancel(context.WithoutCancel(t.Context()))
	done := make(chan error, 1)

	api := newAPI(cfg, serverfiles.New(nil))
	api.Webhook = webhook.Handler(ctx, log, []byte("signing-key"))
	api.Secrets, api.Profiles = service, profiles

	go func() { done <- api.Serve(ctx, log) }()

	t.Cleanup(func() {
		stop()
		requireOK(t, <-done)
	})

	var tcp string

	for range 1 + min(len(socket), 1) {
		select {
		case address := <-addresses:
			if address != socket {
				tcp = address
			}
		case <-time.After(5 * time.Second):
			t.Fatal("no listeners")
		}
	}

	return tcp
}

// The launch that the route accepts is in Temporal's history, without the provider's
// credential, and its execution timeout cuts no limit of AgentLauncher.
func TestLaunchHistory(t *testing.T) {
	t.Parallel()

	var logs bytes.Buffer

	state, values := stateFolder(t), secretstoretest.NewFake(0)
	createProfile(t, state, values)
	send, stop := startSignIns(t, &logs, state, values, nil, noProvider())

	launch := `{"worker":"beta","harness":"claude","llm_profile":"claude-code:try",` +
		`"image_digest":"sha256:` + strings.Repeat("a", 64) + `","prompt":"- Reply with READY"}`
	status, body := send("POST /api/v1/agent-launch-requests", launch)

	requireOK(t, stop())

	// The listener has stopped, but the built-in Temporal service still holds its history.

	accepted := regexp.MustCompile(`temporal=(\S+) namespace=(\S+) launch_id=(\w+) worker=beta`)
	fields := accepted.FindStringSubmatch(logs.String())

	if status != http.StatusAccepted || len(fields) == 0 {
		t.Fatal("no accepted launch with Temporal coordinates:", status, body)
	}

	var opts client.Options

	opts.HostPort, opts.Namespace = fields[1], fields[2]

	conn, err := client.DialContext(t.Context(), opts)
	if err != nil {
		t.Fatal(err)

		return
	}

	defer conn.Close()

	events := conn.GetWorkflowHistory(t.Context(), "agent-launch/"+fields[3], "", false, 0)
	if !events.HasNext() {
		t.Fatal("the accepted workflow has no history")
	}

	event, err := events.Next()
	requireOK(t, err)

	start := event.GetWorkflowExecutionStartedEventAttributes()
	if start.GetTaskQueue().GetName() != "agents/beta" ||
		start.GetWorkflowType().GetName() != "AgentLauncher" || start.GetRetryPolicy() != nil ||
		start.GetWorkflowExecutionTimeout().AsDuration() != time.Hour+time.Minute {
		t.Fatal("Temporal recorded different start options")
	}

	if strings.Contains(event.String()+logs.String(), routeValue) {
		t.Error("the provider credential left the gateway")
	}
}
