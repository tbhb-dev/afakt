// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package server

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"database/sql"
	"errors"
	"io"
	"log/slog"
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/inbound/httpapi"
	"go.tbhb.dev/afakt/internal/adapter/inbound/llmproxy"
	"go.tbhb.dev/afakt/internal/adapter/inbound/supervisorlink"
	"go.tbhb.dev/afakt/internal/adapter/outbound/llmlink"
	"go.tbhb.dev/afakt/internal/adapter/outbound/llmupstream"
	"go.tbhb.dev/afakt/internal/adapter/outbound/llmupstream/llmupstreamtest"
	"go.tbhb.dev/afakt/internal/adapter/outbound/secretstore/secretstoretest"
	"go.tbhb.dev/afakt/internal/adapter/outbound/serverfiles"
	"go.tbhb.dev/afakt/internal/adapter/outbound/store/sqlite"
	"go.tbhb.dev/afakt/internal/adapter/outbound/vendortool"
	"go.tbhb.dev/afakt/internal/app/llmgateway"
	"go.tbhb.dev/afakt/internal/app/llmprofiles"
	"go.tbhb.dev/afakt/internal/app/secrets"
	"go.tbhb.dev/afakt/internal/app/workers"
	"go.tbhb.dev/afakt/internal/domain/agent"
	"go.tbhb.dev/afakt/internal/domain/llm"
	"go.tbhb.dev/afakt/internal/domain/llmprofile"
	"go.tbhb.dev/afakt/internal/domain/network"
	"go.tbhb.dev/afakt/internal/domain/secret"
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/support/faults"
)

const (
	providerName = "api.anthropic.com"
	modelMessage = "POST /v1/messages?beta=true HTTP/1.1\r\nHost: llm.afakt.internal\r\n" +
		"Content-Length: 2\r\nAuthorization: Bearer placeholder\r\nAnthropic-Beta: oauth-2025-04-20\r\n\r\n{}"
)

// saveMargin is far more than what doesn't wait for a save needs to end before it.
const saveMargin = 200 * time.Millisecond

// saveBesideLoad starts to save a second secret. It ends the save once the server also has
// a model request, whose answer comes before the end if it doesn't wait for the save.
func saveBesideLoad(send func(target, body string) (int, string), slow slowStore) {
	go send(createRoute, strings.Replace(signIn(), "claude", "other", 1))

	<-slow.started

	go func() {
		for status := ""; !strings.Contains(status, `"requests":2,`); {
			_, status = send("GET /api/v1/server", "")
		}

		<-time.After(saveMargin)
		close(slow.end)
	}()
}

// waitGone waits until the socket is gone, and expects this many saved values then.
func waitGone(t *testing.T, socket string, values secrets.ValueStore, count int) {
	t.Helper()

	for _, err := os.Lstat(socket); err == nil; _, err = os.Lstat(socket) {
		<-time.After(10 * time.Millisecond)
	}

	keys, err := values.List(t.Context(), "")
	if err != nil || len(keys) != count {
		t.Errorf("without the socket: values %v, %v, want %d", keys, err, count)
	}
}

// standIn is a model provider. Between the two pieces of an answer, it waits for the
// channel that it returns.
func standIn(t *testing.T) (chan<- struct{}, llmupstream.Options) {
	t.Helper()

	next := make(chan struct{})
	answer := func(writer http.ResponseWriter, request *http.Request) {
		if request.Header.Get("Authorization") != "Bearer "+routeValue {
			t.Error("the provider didn't get the secret")
		}

		_, _ = io.WriteString(writer, "one ")
		_ = http.NewResponseController(writer).Flush()

		select {
		case <-next:
			_, _ = io.WriteString(writer, "two")
		case <-request.Context().Done():
		}
	}
	upstream := llmupstreamtest.ServeTLS(t, providerName, answer)

	return next, upstream
}

// supervisor returns what sends a workload's request over the socket and returns the
// answer, once its status and first bytes are the wanted ones.
func supervisor(t *testing.T, socket string) func(status int, start string) io.Reader {
	t.Helper()

	link := llmlink.New(func(ctx context.Context) (net.Conn, error) {
		return new(net.Dialer).DialContext(ctx, unixNetwork, socket)
	}, "workload", "claude-code:try", func(context.Context) {})

	return func(status int, start string) io.Reader {
		t.Helper()

		message := strings.NewReader(modelMessage)
		answer, body, err := link.Send(t.Context(), network.ModelName, message)
		requireOK(t, err)
		t.Cleanup(func() { _ = body.Close() })

		got := make([]byte, len(start))

		_, err = io.ReadFull(body, got)
		if err != nil || answer.Status != status || string(got) != start {
			t.Fatalf("got %d %q, %v, want %d %q", answer.Status, got, err, status, start)
		}

		return body
	}
}

// finish lets the provider end these answers, and reads the rest of each.
func finish(t *testing.T, next chan<- struct{}, answers ...io.Reader) {
	t.Helper()

	for range answers {
		next <- struct{}{}
	}

	for _, answer := range answers {
		rest, err := io.ReadAll(answer)
		if err != nil || string(rest) != "two" {
			t.Errorf("the rest is %q, %v", rest, err)
		}
	}
}

// createProfile makes claude-code:try in the database that the server opens later.
func createProfile(t *testing.T, folder string, values secrets.ValueStore) {
	t.Helper()

	saveProfile(t.Context(), t, folder, values)
}

func saveProfile(
	ctx context.Context, t *testing.T, folder string, values secrets.ValueStore,
) string {
	t.Helper()

	store, _, err := sqlite.Folder{State: folder, Log: nil}.Open(ctx)
	requireOK(t, err)

	deployment, err := store.DeploymentID(ctx)
	requireOK(t, err)

	service := secrets.New(store, values, store, &fakeLock{nil}, slog.Default(), deployment)

	var record secret.Secret

	record.ProjectID, record.Name = defaultProject, "model"
	record.Type, record.Expiry = secret.ClaudeCodeOAuthToken, secret.ExpiryUnknown
	record, err = service.Create(ctx, "tester", record, []byte(routeValue))
	requireOK(t, err)

	view, err := llmprofiles.New(store, store, service).Create(ctx, defaultProject,
		"claude-code", "try", record.ID)
	requireOK(t, errors.Join(err, store.Close()))

	return view.Record.Profile.ID
}

// The whole way, from a supervisor's request to the provider, and a stop during a save.
func TestModelRequests(t *testing.T) {
	t.Parallel()

	var logs bytes.Buffer

	state, values := stateFolder(t), newSlowStore(secretstoretest.NewFake(0))
	link, kept := filepath.Join(state, "link.sock"), filepath.Join(state, "kept")
	createProfile(t, state, values.Fake)

	next, upstream := standIn(t)
	ask := supervisor(t, link)
	send, stop := startSignIns(t, &logs, state, values, func(string) {}, upstream)

	var together [16]io.Reader
	for index := range together {
		together[index] = ask(http.StatusOK, "one ")
	}

	_, busy := send("GET /api/v1/server", "")
	if !strings.Contains(busy, `"requests":16,`) {
		t.Errorf("the status during 16 answers: %s", busy)
	}

	finish(t, next, together[:]...)

	cut, stopped := ask(http.StatusOK, "one "), make(chan error, 1)

	requireOK(t, os.Link(link, kept))

	go send(createRoute, signIn())

	<-values.started

	go func() { stopped <- stop() }()

	// The answer breaks off and the socket goes away while the save still waits.
	_, cutErr := io.ReadAll(cut)

	waitGone(t, link, values, 1)
	close(values.end)

	<-stopped //nolint:errcheck // TestStopWaitsForSave checks it.

	// The next server finds the socket file as a killed one leaves it.
	requireOK(t, os.Rename(kept, link))

	slow := newSlowStore(values.Fake)
	send, stop = startSignIns(t, &logs, state, slow, func(string) {}, upstream)

	saveBesideLoad(send, slow)

	// Both use one secrets service, so the first load waits for the save.
	finish(t, next, ask(http.StatusOK, "one "))

	keys, _ := slow.List(t.Context(), "")

	_, list := send("GET /api/v1/secrets", "")

	requireOK(t, stop())

	if cutErr == nil || len(keys) != 3 || !strings.Contains(list, `"name":"claude"`) ||
		!strings.Contains(logs.String(), "outcome=cancelled") ||
		strings.Contains(logs.String(), routeValue) {
		t.Errorf("the cut: %v, then values %v, list %s, log %s", cutErr, keys, list, &logs)
	}
}

const reportBody = `{"id":"worker_01kc000000e008000000000001","name":"studio","version":"dev",
	"run":3,"sequence":1,"labels":{"os":"linux","architecture":"amd64","hypervisor":""},
	"capacity":{"cpus":4,"memory":"8GiB","workloads":2},
	"allocatable":{"cpus":2,"memory":"4GiB","workloads":1},"workload_overhead":{"memory":"1MiB"},
	"conditions":[{"type":"Ready","status":"true","reason":""}]}`

func checkReport(t *testing.T, link, body string, status int, want string) {
	t.Helper()

	// For a success, send the same report twice. One gets its answer at
	// once, whichever reached the wait first. Cancel the open copy.
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	type result struct {
		status int
		body   string
		err    error
	}

	client := clientTransport(t, unixNetwork, link)
	answers := make(chan result, 2)
	count := 1

	if status == http.StatusOK {
		count++
	}

	for range count {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost,
			"http://localhost/v1/worker-reports", strings.NewReader(body))
		requireOK(t, err)

		go func() {
			resp, err := client.RoundTrip(req)
			if err != nil {
				answers <- result{0, "", err}

				return
			}

			data, err := io.ReadAll(resp.Body)
			answers <- result{resp.StatusCode, string(data), errors.Join(err, resp.Body.Close())}
		}()
	}

	reply := <-answers
	requireOK(t, reply.err)

	got, answer := reply.status, reply.body
	if got != status || !strings.Contains(answer, want) {
		t.Errorf("report: %d %s, want %d %s", got, answer, status, want)
	}
}

const noWorkers = "SELECT 1 WHERE NOT EXISTS (SELECT 1 FROM workers)"

func checkReports(t *testing.T, link string, database *sql.DB) {
	t.Helper()

	full := reportBody + strings.Repeat(" ", (64<<10)-len(reportBody))
	for _, pair := range [][2]string{
		{`"run":3`, `"run":0`},
		{`"sequence":1`, `"sequence":1,"other":1`},
		{`"amd64"`, `"amd64","x":"x"`},
		{`"sequence":1`, `"sequence":0`},
		{`"version":"dev",`, ""},
		{`"run":3`, `"run":"3"`},
		{`"name"`, `"name":"same","name"`},
		{"}]}", "}]}!"},
		{"worker_0", "worker_8"},
		{"8GiB", "0.5GiB"},
		{"1MiB", "9223372036854775808B"},
		{"true", "false"},
		{`"reason":""`, `"reason":"busy"`},
		{reportBody, full + " "},
	} {
		body := strings.Replace(reportBody, pair[0], pair[1], 1)
		checkReport(t, link, body, 400, "invalid-request")
	}

	requireOK(t, database.QueryRowContext(t.Context(), noWorkers).Scan(new(int)))
	checkReport(t, link, full, 200, "{}")

	other := strings.NewReplacer("000001", "000002", "studio", "other").Replace(reportBody)
	checkReport(t, link, other, 200, "{}")

	next := strings.Replace(reportBody, `"sequence":1`, `"sequence":2`, 1)
	checkReport(t, link, strings.Replace(next, "studio", "other", 1), 409, "name-in-use")
	checkReport(t, link, strings.Replace(next, "8GiB", "9GiB", 1), 200, "{}")
	checkReport(t, link, strings.Replace(reportBody, "studio", "other", 1), 200, "{}")

	const saved = "SELECT 1 FROM workers WHERE name='studio' AND capacity_memory_bytes=9663676416"
	requireOK(t, database.QueryRowContext(t.Context(), saved).Scan(new(int)))
}

// A locked database fails one request in words of its own, and the next one after the
// lock works at once.
func TestModelRequestsWithLockedDatabase(t *testing.T) {
	t.Parallel()

	var logs bytes.Buffer

	ctx, state, values := t.Context(), stateFolder(t), secretstoretest.NewFake(0)
	createProfile(t, state, values)

	next, upstream := standIn(t)
	ask := supervisor(t, filepath.Join(state, "link.sock"))
	_, stop := startSignIns(t, &logs, state, values, nil, upstream)

	database, err := sql.Open("sqlite", filepath.Join(state, "server.db"))
	requireOK(t, err)

	defer func() { requireOK(t, database.Close()) }()

	checkReports(t, filepath.Join(state, "link.sock"), database)

	other, err := database.Conn(ctx)
	requireOK(t, err)

	_, err = other.ExecContext(ctx, "BEGIN EXCLUSIVE")
	requireOK(t, err)

	const refusal = `{"type":"error","error":{"type":"api_error","message":"afakt LLM gateway: ` +
		`database-unavailable: LLM profile claude-code:try: afakt can't read its database`

	ask(http.StatusServiceUnavailable, refusal)

	_, err = other.ExecContext(ctx, "ROLLBACK")
	requireOK(t, errors.Join(err, other.Close()))

	finish(t, next, ask(http.StatusOK, "one "))
	requireOK(t, stop())
}

// serveModels answers model requests with the secrets of claude-code:try and
// codex:try until the test ends, and returns the path of the socket.
func serveModels(
	t *testing.T,
	upstream llmupstream.Options,
	requests *httpapi.Requests,
	reports *workers.Service,
) (string, func()) {
	t.Helper()

	log, state, values := slog.Default(), stateFolder(t), secretstoretest.NewFake(0)
	createProfile(t, state, values)
	createCodexProfile(t, state, values)
	createAgyProfile(t, state, values)

	store, _, err := sqlite.Folder{State: state, Log: nil}.Open(t.Context())
	requireOK(t, err)
	t.Cleanup(func() { requireOK(t, store.Close()) })

	service := secrets.New(store, values, store, &fakeLock{nil}, log, deploymentOf(t, store))
	cfg := listenerConfig("127.0.0.1", "")
	cfg.Folders.Link = filepath.Join(state, "link.sock")

	gateway := newGateway(log, llmprofiles.New(store, store, service), upstream, nil)
	opts := modelOptions(
		cfg, requests, serverfiles.New(log), httpapi.Checks{}, new(reached),
	)
	opts.Reports = reports
	stop := supervisorlink.Start(t.Context(), log, opts, gateway)
	t.Cleanup(stop)

	return cfg.Folders.Link, stop
}

// A restart that waits for the server's work also waits for the answers of models.
func TestModelRequestsCount(t *testing.T) {
	t.Parallel()

	var requests httpapi.Requests

	next, upstream := standIn(t)
	link, _ := serveModels(t, upstream, &requests, nil)
	ask := supervisor(t, link)
	answer := ask(http.StatusOK, "one ")
	during := requests.Running()

	finish(t, next, answer)

	if after := requests.Running(); during != 1 || after != 0 {
		t.Errorf("%d requests during the answer and %d after it, want 1 and 0", during, after)
	}

	requests.Drain(func() {})
	close(next) // The provider would answer at once.
	ask(http.StatusServiceUnavailable, "the server is about to stop")
}

// A server that can't listen also closes link.sock before it waits for a save.
func TestFailureDuringSave(t *testing.T) {
	t.Parallel()

	var listen net.ListenConfig

	var request secrets.NewSecret

	state, values := stateFolder(t), newSlowStore(secretstoretest.NewFake(0))
	ctx, log, link := t.Context(), slog.Default(), filepath.Join(state, "link.sock")
	store, _, err := sqlite.Folder{State: state, Log: nil}.Open(ctx)
	requireOK(t, err)

	cfg := listenerConfig("127.0.0.1", filepath.Join(state, "taken"))
	cfg.Folders.Store, cfg.Folders.Link = state, link
	cfg.TemporalAddress, cfg.TemporalNamespace = "", "" // The only embedded Temporal here.

	taken, err := listen.Listen(ctx, unixNetwork, cfg.Server.Socket)
	if taken == nil {
		t.Fatal(err)

		return
	}

	service := secrets.New(store, values, store, &fakeLock{nil}, log, deploymentOf(t, store))
	//nolint:exhaustive // As in secretProviders.
	claude := map[secret.Type]secrets.Provider{secret.ClaudeCodeOAuthToken: fakeClaude(nil)}
	homes, err := vendortool.PrepareSignIns(ctx, log, cfg.Folders.Store)
	refusal := secrets.Refusal(cfg.PostgresURL != "", err)
	creator := secrets.NewCreator(service, claude, homes, refusal)
	gateway := newGateway(log, llmprofiles.New(store, store, service), provider(), nil)

	request.Record.Name, request.Record.Type = "claude", secret.ClaudeCodeOAuthToken
	request.Record.ProjectID, request.Actor, request.SkipCheck = defaultProject, "tester", true
	request.Value = secret.NewBytes([]byte(routeValue))
	saved, done, files := make(chan error, 1), make(chan error, 1), serverfiles.New(nil)

	go func() { _, err := creator.Create(ctx, request); saved <- err }()

	<-values.started

	api, err := newAPI(cfg, files)
	requireOK(t, err)

	go func() { done <- runServer(ctx, log, cfg, secret.Bytes{}, creator, gateway, files, api, nil) }()

	// The server looks for a program behind its path once link.sock is open.
	_, err = taken.Accept()
	requireOK(t, err)
	waitGone(t, link, values, 0)

	err = values.endSave(t, time.After(saveMargin), done)
	if err == nil || !strings.Contains(err.Error(), "a program answers") {
		t.Errorf("a taken socket: %v", err)
	}

	waitGone(t, link, values, 1)

	requireOK(t, errors.Join(<-saved, store.Close()))
}

// A lost model socket fails readiness and fresh proxies while an open connection
// still works. Returning the file or restarting the server restores readiness.
func TestModelSocketReadiness(t *testing.T) {
	t.Parallel()

	var logs bytes.Buffer

	state, values := stateFolder(t), secretstoretest.NewFake(0)
	link, away := filepath.Join(state, "link.sock"), filepath.Join(state, "link.away")
	createProfile(t, state, values)

	next, upstream := standIn(t)
	ask := supervisor(t, link)
	send, stop := startSignIns(t, &logs, state, values, nil, upstream)

	finish(t, next, ask(http.StatusOK, "one "))
	checkProbe(t, send, "/readyz", http.StatusOK,
		`{"database":true,"model_socket":true,"socket":true,"temporal":true}`)

	requireOK(t, os.Rename(link, away))
	checkProbe(t, send, "/readyz", http.StatusServiceUnavailable, `"model_socket":false`)
	checkProbe(t, send, "/api/v1/health", http.StatusOK, `"model_socket":false`)
	checkProbe(t, send, "/healthz", http.StatusOK, `"status":"ok"`)
	finish(t, next, ask(http.StatusOK, "one "))

	fresh := harness(t, link, "claude-code:try")
	refused := fresh(modelMessage)

	err := refused.Body.Close()
	if err != nil || refused.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("fresh proxy without socket: %d, %v", refused.StatusCode, err)
	}

	requireOK(t, os.Rename(away, link))
	checkProbe(t, send, "/readyz", http.StatusOK, `"model_socket":true`)

	requireOK(t, os.Remove(link))
	checkProbe(t, send, "/readyz", http.StatusServiceUnavailable, `"model_socket":false`)
	requireOK(t, stop())

	send, stop = startSignIns(t, &logs, state, values, nil, upstream)
	checkProbe(t, send, "/readyz", http.StatusOK, `"model_socket":true`)
	expectFreshAnswer(t, next, fresh)
	requireOK(t, stop())

	for _, want := range []string{
		"fault=model-socket-missing subject=link.sock state=unresolved",
		"fault=model-socket-missing subject=link.sock state=ended",
	} {
		if !strings.Contains(logs.String(), want) {
			t.Errorf("log missing %q:\n%s", want, &logs)
		}
	}
}

func checkProbe(
	t *testing.T, send func(target, body string) (int, string),
	route string, wantStatus int, wantBody string,
) {
	t.Helper()

	status, body := send("GET "+route, "")
	if status != wantStatus || !strings.Contains(body, wantBody) {
		t.Fatalf("%s: got %d %q, want %d containing %q",
			route, status, body, wantStatus, wantBody)
	}
}

func expectFreshAnswer(t *testing.T, next chan<- struct{}, fresh func(string) *http.Response) {
	t.Helper()

	restarted := fresh(modelMessage)
	defer func() { _ = restarted.Body.Close() }()

	head := make([]byte, len("one "))

	_, err := io.ReadFull(restarted.Body, head)
	if err != nil || restarted.StatusCode != http.StatusOK || string(head) != "one " {
		t.Fatalf("fresh proxy after restart: %d %q, %v", restarted.StatusCode, head, err)
	}

	finish(t, next, restarted.Body)
}

// A server without a gateway still checks its socket and answers the workload's proxy.
func TestNoGateway(t *testing.T) {
	t.Parallel()

	cfg := listenerConfig("127.0.0.1", "")
	cfg.Folders.Link = filepath.Join(stateFolder(t), "link.sock")
	log, checks := slog.Default(), httpapi.Checks{}
	opts := modelOptions(cfg, new(httpapi.Requests), serverfiles.New(log), checks, new(reached))

	defer supervisorlink.Start(t.Context(), log, opts, nil)()

	ready := checks[serverfiles.ModelSocket]
	if ready == nil || !ready(t.Context()) {
		t.Fatal("link.sock isn't ready without a gateway")
	}

	checkNoGateway(t, cfg.Folders.Link)
	requireOK(t, os.Remove(cfg.Folders.Link))

	if ready(t.Context()) {
		t.Error("still ready without link.sock")
	}
}

func checkNoGateway(t *testing.T, socket string) {
	t.Helper()

	answer := harness(t, socket, "claude-code:try")(modelMessage)
	body, err := io.ReadAll(answer.Body)
	requireOK(t, errors.Join(err, answer.Body.Close()))

	const want = `{"type":"error","error":{"type":"api_error","message":"afakt LLM gateway: ` +
		`gateway-unavailable: this server takes no model requests"}}` + "\n"

	if answer.StatusCode != http.StatusServiceUnavailable || string(body) != want ||
		answer.Header.Get("Content-Type") != "application/json" ||
		answer.Header.Get("Afakt-Llm-Gateway-Error") != "gateway-unavailable" {
		t.Errorf("without a gateway: %d %v %q", answer.StatusCode, answer.Header, body)
	}
}

// The API works without the supervisor link.
func TestNoModels(t *testing.T) {
	t.Parallel()

	socket := filepath.Join(socketFolder(t), "link.sock")

	// TestPooledStart has the server without a lock.
	for name, test := range map[string]struct {
		link, api, warning string
		binds              int // How many of the config's.
	}{
		"no path":      {"", "", "no absolute path for link.sock", 2},
		"long path":    {"/" + strings.Repeat("s", 108), "", "exceeds", 2},
		"no folder":    {"/dev/null/run/link.sock", "", "not a directory", 2},
		"API's socket": {socket, filepath.Dir(socket) + "/LINK.sock", "same path", 2},
		"no Unix":      {filepath.Join(socketFolder(t), "link.sock"), "", "", 1},
	} {
		var logs bytes.Buffer

		log := slog.New(slog.NewTextHandler(&logs, nil))
		cfg := listenerConfig("127.0.0.1", test.api)
		cfg.Folders.Link = test.link
		cfg.Server.UnauthenticatedBinds = cfg.Server.UnauthenticatedBinds[:test.binds]

		gateway, checks := newGateway(log, nil, provider(), nil), httpapi.Checks{}
		stop := supervisorlink.Start(t.Context(), log, modelOptions(
			cfg, new(httpapi.Requests), serverfiles.New(log), checks, new(reached),
		), gateway)

		_, err := os.Lstat(test.link)
		if err == nil || !strings.Contains(logs.String(), test.warning) ||
			(logs.Len() == 0) != (test.warning == "") {
			t.Errorf("%s: socket %v, log %q, want %q", name, err, &logs, test.warning)
		}

		if name == "long path" {
			checkLongPathLog(t, logs.String(), test.link)
		}

		check, hasCheck := checks[serverfiles.ModelSocket]
		ready := hasCheck && check(t.Context())
		wantCheck := test.binds == 2 && test.link != ""

		if hasCheck != wantCheck || ready {
			t.Errorf("%s: model_socket check present=%t, want %t, ready=%t",
				name, hasCheck, wantCheck, ready)
		}

		addresses := make(chan string, 2)
		tcp := serveAPI(t, slog.New(listenerLog{log.Handler(), addresses}), addresses,
			test.api)

		wantHealthy(t, name, tcp)
		stop()
	}
}

func wantHealthy(t *testing.T, name, tcp string) {
	t.Helper()

	status, body := caller(t, "tcp", tcp)("GET /healthz", "")
	if status != http.StatusOK {
		t.Errorf("%s: the API answers %d %s", name, status, body)
	}
}

func checkLongPathLog(t *testing.T, logged, link string) {
	t.Helper()

	for _, want := range []string{
		link, strconv.Itoa(len(link)) + " bytes", "-byte limit", "AFAKT_STORAGE_ASSETS", "HOME",
	} {
		if !strings.Contains(logged, want) {
			t.Errorf("long path: log %q missing %q", logged, want)
		}
	}
}

// The server's own policy refuses a private address, and the agent is told so in words
// of afakt's own. Run connects through the same provider.
func TestRefusedAddress(t *testing.T) {
	t.Parallel()

	var logs bytes.Buffer

	// The real policy also refuses what the table of TestStrictDial only simulates.
	for address, want := range map[string]string{
		"no-port": "dial", "127.0.0.1:https": "dial",
		"127.0.0.1:443":      "refused the address of 127.0.0.1: loopback address",
		"afakt.internal:443": network.ErrDenied.Error(),
	} {
		conn, err := provider().Dial(t.Context(), "tcp", address)
		if conn != nil || err == nil || !strings.HasPrefix(err.Error(), want) {
			t.Errorf("%s: %v, want %q", address, err, want)
		}
	}

	// The provider's address is always the private one.
	upstream, answer := provider(), httptest.NewRecorder()
	strict := upstream.Dial
	upstream.Dial = func(ctx context.Context, family, _ string) (net.Conn, error) {
		return strict(ctx, family, "10.0.0.1:443")
	}

	log := slog.New(slog.NewTextHandler(&logs, nil))
	forwarder := llmgateway.NewForwarder(llmupstream.New(upstream), log,
		llmgateway.Timeout(faults.LogReporter{Log: log}, time.Now))

	binding := llmgateway.Binding{
		Scope: llm.ModelScope{
			WorkloadID:    "workload",
			SecretID:      "secret",
			SecretVersion: 1,
			Host:          "",
		},
		Profile: llmprofile.Ref{Provider: llmprofile.ClaudeCode, Name: "try"},
	}
	forwarder.Forward(t.Context(), answer, strings.NewReader(modelMessage), routeValue, binding)

	const told = "upstream-unreachable: afakt refused the model provider's address"

	body := answer.Body.String()
	if answer.Code != http.StatusBadGateway ||
		!strings.HasSuffix(body, " gateway: "+told+"\"}}\n") ||
		!strings.Contains(logs.String(), `msg="model request" `+
			`error="refused the address of 10.0.0.1: private address" workload_id=`) ||
		strings.Contains(body+logs.String(), routeValue) {
		t.Errorf("told %d %s, logged %s", answer.Code, body, &logs)
	}
}

// A list never loads a secret, so only the gateway's own load can make it say ready.
func TestGatewaySharesProfiles(t *testing.T) {
	t.Parallel()

	const listRoute = "GET /api/v1/llm-profiles"

	var logs bytes.Buffer

	state, values := stateFolder(t), secretstoretest.NewFake(0)
	createProfile(t, state, values)

	next, upstream := standIn(t)
	send, stop := startSignIns(t, &logs, state, values, nil, upstream)
	_, before := send(listRoute, "")

	finish(t, next, supervisor(t, filepath.Join(state, "link.sock"))(http.StatusOK, "one "))

	_, after := send(listRoute, "")

	requireOK(t, stop())

	if !strings.Contains(before, `"state":"not-loaded"`) ||
		!strings.Contains(after, `"state":"ready"`) {
		t.Errorf("before a model request: %s, after it: %s", before, after)
	}
}

// harness returns what sends a message as a program in a workload with the LLM profile
// does. The workload's model proxy uses the server's socket.
func harness(t *testing.T, socket, profile string) func(message string) *http.Response {
	t.Helper()

	authority, err := llmproxy.NewCA()
	if authority == nil {
		t.Fatal(err)

		return nil
	}

	proxy, err := llmproxy.New(authority, llmlink.New(func(ctx context.Context) (net.Conn, error) {
		return new(net.Dialer).DialContext(ctx, unixNetwork, socket)
	}, "workload", profile, func(context.Context) {}))
	requireOK(t, err)

	done := make(chan struct{})

	go func() {
		defer close(done)

		proxy.Run(t.Context())
	}()

	t.Cleanup(func() { <-done })

	config := new(tls.Config)
	config.ServerName, config.RootCAs = network.ModelName, x509.NewCertPool()
	config.RootCAs.AppendCertsFromPEM(authority.CertificatePEM())

	return func(message string) *http.Response {
		t.Helper()

		tunnel, err := proxy.Dial(t.Context(), network.ModelName, 443)
		requireOK(t, err)

		conn := tls.Client(tunnel, config)
		_, err = io.WriteString(conn, message)
		requireOK(t, err)

		return readAnswer(t, conn, message)
	}
}

// readRequest returns the next request on conn with all its bytes, or nothing at the end.
func readRequest(conn io.Reader) string {
	var raw bytes.Buffer

	// A harness sends one request at a time, so the reader takes no byte of the next.
	request, err := http.ReadRequest(bufio.NewReader(io.TeeReader(conn, &raw)))
	if err != nil {
		return ""
	}

	_, _ = io.Copy(io.Discard, request.Body)

	return raw.String()
}

// recordProvider returns the options to reach a provider at name that sends
// each request to seen, byte for byte, and answers it with reply.
func recordProvider(t *testing.T, name, reply string, seen chan<- string) llmupstream.Options {
	t.Helper()

	config, roots := llmupstreamtest.Certify(t, name)

	return llmupstream.Options{
		Roots: roots,
		Dial: func(_ context.Context, _, address string) (net.Conn, error) {
			if address != name+":443" {
				t.Errorf("connected to %s", address)
			}

			near, far := net.Pipe()

			go func() {
				conn := tls.Server(far, config)
				for raw := readRequest(conn); raw != ""; raw = readRequest(conn) {
					seen <- raw

					_, _ = io.WriteString(conn, reply)
				}

				_ = far.Close()
			}()

			return near, nil
		},
	}
}

// A request from a workload with each kind of profile goes through the server to that
// profile's own provider, with the credential of that profile in place of the
// placeholder. The details of each provider are the gateway's tests.
func TestProfilesReachTheirProvider(t *testing.T) {
	t.Parallel()

	const reply = "HTTP/1.1 200 OK\r\nContent-Length: 6\r\nSet-Cookie: c=d\r\nSet-Cookie: a=b\r\n\r\ntheirs"

	wantHeader := http.Header{"Content-Length": {"6"}, "Set-Cookie": {"c=d", "a=b"}}

	for profile, test := range map[string]struct{ provider, request, token, account string }{
		"claude-code:try": {providerName, modelMessage, routeValue, ""},
		"codex:try": {
			chatGPT,
			"POST /backend-api/codex/responses" + codexHead + "chatgpt-account-id: placeholder\r\n" +
				"content-length: 2\r\n\r\n{}",
			codexAccess, codexAccount,
		},
		"agy:try": {
			agyAPIHost,
			"POST /v1internal:streamGenerateContent?alt=sse" + agyHead + "Content-Length: 2\r\n\r\n{}",
			routeValue, "",
		},
	} {
		seen := make(chan string, 1)
		link, _ := serveModels(t, recordProvider(t, test.provider, reply, seen),
			new(httpapi.Requests), nil)
		ask := harness(t, link, profile)
		want := strings.NewReplacer(
			"Bearer placeholder", "Bearer "+test.token,
			"account-id: placeholder", "account-id: "+test.account,
			"Host: "+network.ModelName, "Host: "+test.provider,
			"host: "+network.ModelName, "host: "+test.provider,
		).Replace(test.request)

		answer := ask(test.request)
		body, err := io.ReadAll(answer.Body)
		requireOK(t, err)
		requireOK(t, answer.Body.Close())

		if sent := <-seen; sent != want || string(body) != "theirs" ||
			!maps.EqualFunc(answer.Header, wantHeader, slices.Equal) {
			t.Errorf("%s: the provider got\n%q\nwant\n%q\nthe harness got %q",
				profile, sent, want, body)
		}
	}
}

// reached is a server's link that notes what a workload reaches on it.
type reached struct{ models, repositories atomic.Int32 }

func (r *reached) Serve(
	_ context.Context, writer http.ResponseWriter, message io.Reader, _, _ string,
) {
	r.models.Add(1)

	_, _ = io.Copy(io.Discard, message)
	_, _ = io.WriteString(writer, "model")
}

func (r *reached) Bundle(context.Context, string) (workload.BundleInfo, io.ReadCloser, error) {
	r.repositories.Add(1)

	return workload.BundleInfo{}, nil, agent.ErrNoRepository
}

// The repositories of launches are on the same socket as the models. Whatever a program in
// a workload asks for, it only ever reaches a model.
func TestWorkloadReachesNoRepository(t *testing.T) {
	t.Parallel()

	const route = "/v1/agent-launches/launch/repository"

	socket := filepath.Join(stateFolder(t), "link.sock")
	listener, err := new(net.ListenConfig).Listen(t.Context(), unixNetwork, socket)
	requireOK(t, err)

	seen, done := new(reached), make(chan error, 1)
	ctx, stop := context.WithCancel(t.Context())

	go func() {
		var opts supervisorlink.Options

		opts.Own, opts.Repositories = func(net.Conn) bool { return true }, seen
		done <- supervisorlink.Serve(ctx, slog.Default(), listener, opts, seen)
	}()

	send := harness(t, socket, "claude-code:try")

	for _, message := range []string{
		"GET " + route + " HTTP/1.1\r\nHost: llm.afakt.internal\r\n\r\n",
		"GET " + route + " HTTP/1.1\r\nHost: afakt\r\n\r\n",
		"GET http://afakt" + route + " HTTP/1.1\r\nHost: afakt\r\n\r\n",
		"GET /../.." + route + " HTTP/1.1\r\nHost: llm.afakt.internal\r\n\r\n",
		"POST " + route + " HTTP/1.1\r\nHost: llm.afakt.internal\r\n" +
			"X-Http-Method-Override: GET\r\nContent-Length: 0\r\n\r\n",
	} {
		before := seen.models.Load()
		response := send(message)
		answer, _ := io.ReadAll(response.Body)
		_ = response.Body.Close()

		t.Logf("%d %q for %q", response.StatusCode, answer, message)

		if seen.models.Load() == before && response.StatusCode < http.StatusBadRequest {
			t.Errorf("status %d without a model for %q", response.StatusCode, message)
		}
	}

	stop()
	requireOK(t, <-done)

	if seen.repositories.Load() != 0 || seen.models.Load() == 0 {
		t.Errorf("the workload reached %d repositories and %d models",
			seen.repositories.Load(), seen.models.Load())
	}
}
