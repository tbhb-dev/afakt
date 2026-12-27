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
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"


	"go.tbhb.dev/afakt/internal/adapter/inbound/httpapi"
	"go.tbhb.dev/afakt/internal/adapter/inbound/llmproxy"
	"go.tbhb.dev/afakt/internal/adapter/outbound/llmlink"
	"go.tbhb.dev/afakt/internal/adapter/outbound/llmupstream"
	"go.tbhb.dev/afakt/internal/adapter/outbound/llmupstream/llmupstreamtest"
	"go.tbhb.dev/afakt/internal/adapter/outbound/secretstore/secretstoretest"
	"go.tbhb.dev/afakt/internal/adapter/outbound/serverfiles"
	"go.tbhb.dev/afakt/internal/app/llmgateway"
	"go.tbhb.dev/afakt/internal/app/llmprofiles"
	"go.tbhb.dev/afakt/internal/app/secrets"
	"go.tbhb.dev/afakt/internal/domain/llm"
	"go.tbhb.dev/afakt/internal/domain/llmprofile"
	"go.tbhb.dev/afakt/internal/domain/network"
	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/secret"
	"go.tbhb.dev/afakt/internal/support/faults"
)

const (
	providerName = "api.anthropic.com"
	hostile      = "hostile.example"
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
func waitGone(t *testing.T, socket string, values port.SecretValueStore, count int) {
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
func createProfile(t *testing.T, folder string, values port.SecretValueStore) {
	t.Helper()

	store, err := openStore(t.Context(), folder)
	requireOK(t, err)

	deployment := deploymentOf(t, store)
	service := secrets.New(store, values, store, &fakeLock{nil}, slog.Default(), deployment)
	_, err = llmprofiles.New(store, store, service).Create(t.Context(), defaultProject,
		"claude-code", "try", createSecrets(t, service, "model")["model"])
	requireOK(t, errors.Join(err, store.Close()))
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
	t *testing.T, upstream llmupstream.Options, requests *httpapi.Requests,
) string {
	t.Helper()

	log, state, values := slog.Default(), stateFolder(t), secretstoretest.NewFake(0)
	createProfile(t, state, values)
	createCodexProfile(t, state, values)
	createAgyProfile(t, state, values)

	store, err := openStore(t.Context(), state)
	requireOK(t, err)
	t.Cleanup(func() { requireOK(t, store.Close()) })

	service := secrets.New(store, values, store, &fakeLock{nil}, log, deploymentOf(t, store))
	cfg := listenerConfig("127.0.0.1", "")
	cfg.Folders.Link = filepath.Join(state, "link.sock")

	gateway := newGateway(log, llmprofiles.New(store, store, service), upstream, nil)
	t.Cleanup(startModels(t.Context(), log, cfg, gateway, requests,
		serverfiles.New(log), httpapi.Checks{}))

	return cfg.Folders.Link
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

// readAnswer returns the answer to message, which sets whether it has a body.
func readAnswer(t *testing.T, conn io.Reader, message string) *http.Response {
	t.Helper()

	var asked http.Request

	asked.Method, _, _ = strings.Cut(message, " ")

	answer, err := http.ReadResponse(bufio.NewReader(conn), &asked)
	if answer == nil {
		t.Fatal(err)

		return new(http.Response)
	}

	return answer
}

// encoded has "one " and "two" for each Accept-Encoding, as a compressor flushes them.
func encoded() map[string][2]string {
	return map[string][2]string{
		"": {"one ", "two"},
		"gzip": {
			"\x1f\x8b\x08\x00\x00\x00\x00\x00\x00\x03\xca\xcfKU\x00\x00\x00\x00\xff\xff",
			"+)\xcf\x07\x00/\x89\x07\xcd\x07\x00\x00\x00",
		},
		"br":   {"\x8b\x01\x80one ", "\x10\x00\x08two\x03"},
		"zstd": {"\x28\xb5\x2f\xfd\x00X\x20\x00\x00one ", "\x19\x00\x00two"},
	}
}

// The whole way, from a program in a workload to the provider: Accept-Encoding gets
// there as it was sent, or not at all, and the compressed bytes come back.
func TestCompressedAnswers(t *testing.T) {
	t.Parallel()

	// If the first part never arrives, the provider gives up instead of waiting for the
	// time limit of the whole suite.
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()

	next := make(chan struct{}, len(encoded())) // A failed answer leaves one behind.
	answer := func(writer http.ResponseWriter, request *http.Request) {
		coding := strings.Join(request.Header.Values("Accept-Encoding"), "|")

		parts, known := encoded()[coding]
		if !known {
			t.Errorf("the provider got Accept-Encoding %q", coding)

			return
		}

		if coding != "" {
			writer.Header().Set("Content-Encoding", coding)
		}

		if request.Header.Get("X-Whole") != "" {
			_, _ = io.WriteString(writer, parts[0]+parts[1])

			return
		}

		_, _ = io.WriteString(writer, parts[0])
		_ = http.NewResponseController(writer).Flush()

		select {
		case <-next:
			_, _ = io.WriteString(writer, parts[1])
		case <-ctx.Done():
		}
	}
	upstream := llmupstreamtest.ServeTLS(t, providerName, answer)
	ask := harness(t, serveModels(t, upstream, new(httpapi.Requests)), "claude-code:try")

	for coding, parts := range encoded() {
		message := modelMessage
		if coding != "" {
			message = strings.Replace(message, "Host:", "Accept-Encoding: "+coding+"\r\nHost:", 1)
		}

		together := strings.Replace(message, "Host:", "X-Whole: 1\r\nHost:", 1)
		//nolint:bodyclose // requireAnswer closes it.
		requireAnswer(t, ask(together), coding, parts, func() {})
		// The provider sends the second part only once the first one has arrived.
		//nolint:bodyclose // requireAnswer closes it.
		requireAnswer(t, ask(message), coding, parts, func() { next <- struct{}{} })
	}
}

// requireAnswer reads the first part of the answer, calls between, and reads the rest.
func requireAnswer(
	t *testing.T, answer *http.Response, coding string, parts [2]string, between func(),
) {
	t.Helper()

	first := make([]byte, len(parts[0]))
	_, firstErr := io.ReadFull(answer.Body, first)

	between()

	rest, restErr := io.ReadAll(answer.Body)
	requireOK(t, errors.Join(firstErr, restErr, answer.Body.Close()))

	got := string(first) + string(rest)
	if got != parts[0]+parts[1] || answer.Header.Get("Content-Encoding") != coding {
		t.Errorf("%q: got %q with %v", coding, got, answer.Header)
	}
}

// A restart that waits for the server's work also waits for the answers of models.
func TestModelRequestsCount(t *testing.T) {
	t.Parallel()

	var requests httpapi.Requests

	next, upstream := standIn(t)
	ask := supervisor(t, serveModels(t, upstream, &requests))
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
	store, err := openStore(ctx, state)
	requireOK(t, err)

	cfg := listenerConfig("127.0.0.1", filepath.Join(state, "taken"))
	cfg.Folders.Store, cfg.Folders.Link = state, link

	taken, err := listen.Listen(ctx, unixNetwork, cfg.Server.Socket)
	if taken == nil {
		t.Fatal(err)

		return
	}

	service := secrets.New(store, values, store, &fakeLock{nil}, log, deploymentOf(t, store))
	//nolint:exhaustive // As in secretProviders.
	claude := map[secret.Type]port.SecretProvider{secret.ClaudeCodeOAuthToken: fakeClaude(nil)}
	homes, refusal := signInHomes(ctx, log, cfg)
	creator := secrets.NewCreator(service, claude, homes, refusal)
	gateway := newGateway(log, llmprofiles.New(store, store, service), provider(), nil)

	request.Record.Name, request.Record.Type = "claude", secret.ClaudeCodeOAuthToken
	request.Record.ProjectID, request.Actor, request.SkipCheck = defaultProject, "tester", true
	request.Value = port.NewSecretValue([]byte(routeValue))
	saved, done, files := make(chan error, 1), make(chan error, 1), serverfiles.New(nil)

	go func() { _, err := creator.Create(ctx, request); saved <- err }()

	<-values.started

	go func() {
		done <- runServer(ctx, log, cfg, store, nil, service, creator, nil, gateway, files, nil)
	}()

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
	checkProbe(t, send, "/readyz", http.StatusOK, `"model_socket":true`)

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

// The API works without the model listener.
func TestNoModels(t *testing.T) {
	t.Parallel()

	socket := filepath.Join(socketFolder(t), "link.sock")

	// TestPooledStart has the server without a lock.
	for name, test := range map[string]struct {
		link, api, warning string
		binds              int // How many of the config's.
	}{
		"long path":    {"/" + strings.Repeat("s", 108), "", "exceeds", 2},
		"no folder":    {"/dev/null/run/link.sock", "", "not a directory", 2},
		"API's socket": {socket, filepath.Dir(socket) + "/LINK.sock", "same path", 2},
		"no Unix":      {socket, "", "", 1},
	} {
		var logs bytes.Buffer

		log := slog.New(slog.NewTextHandler(&logs, nil))
		cfg := listenerConfig("127.0.0.1", test.api)
		cfg.Folders.Link = test.link
		cfg.Server.UnauthenticatedBinds = cfg.Server.UnauthenticatedBinds[:test.binds]

		gateway, checks := newGateway(log, nil, provider(), nil), httpapi.Checks{}
		stop := startModels(t.Context(), log, cfg, gateway, new(httpapi.Requests),
			serverfiles.New(log), checks)

		_, err := os.Lstat(test.link)
		if err == nil || !strings.Contains(logs.String(), test.warning) ||
			(logs.Len() == 0) != (test.warning == "") {
			t.Errorf("%s: socket %v, log %q, want %q", name, err, &logs, test.warning)
		}

		if name == "long path" {
			checkLongPathLog(t, logs.String(), test.link)
		}

		check, hasCheck := checks[serverfiles.ModelSocket]
		if hasCheck != (test.binds == 2) || (hasCheck && check(t.Context())) {
			t.Errorf("%s: model_socket check present=%t, want %t, ready=%t",
				name, hasCheck, test.binds == 2, hasCheck && check(t.Context()))
		}

		checkListeners(t, cfg, 1+min(len(test.api), 1))
		stop()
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

func claudeBinding(profile string) llmgateway.Binding {
	return llmgateway.Binding{
		Scope: llm.ModelScope{
			WorkloadID: "workload", SecretID: "secret", SecretVersion: 1, Host: "",
		},
		Profile: llmprofile.Ref{Provider: llmprofile.ClaudeCode, Name: profile},
	}
}

// checkRefusal sends a request through the gateway, and expects exactly this text for
// the agent and this error in the log.
func checkRefusal(t *testing.T, upstream llmupstream.Options, told, logged string) {
	t.Helper()

	var logs bytes.Buffer

	answer, log := httptest.NewRecorder(), slog.New(slog.NewTextHandler(&logs, nil))
	forwarder := llmgateway.NewForwarder(llmupstream.New(upstream), log,
		llmgateway.Timeout(faults.LogReporter{Log: log}, time.Now))
	forwarder.Forward(
		t.Context(), answer, strings.NewReader(modelMessage), routeValue, claudeBinding("try"),
	)

	body := answer.Body.String()
	t.Logf("the agent gets %sthe log has %s", body, &logs)

	if answer.Code != http.StatusBadGateway ||
		!strings.HasSuffix(body, " gateway: "+told+"\"}}\n") ||
		!strings.Contains(logs.String(), `msg="model request"`+logged+" workload_id=") {
		t.Errorf("told %d %s, want %q\nlogged %s, want %q", answer.Code, body, told, &logs, logged)
	}

	for _, secret := range []string{hostile, routeValue} {
		if strings.Contains(body+logs.String(), secret) {
			t.Errorf("%q is in %s or %s", secret, body, &logs)
		}
	}
}

// The log says why afakt refused a provider, in afakt's own words alone, although all
// that this one sends has its name in it.
func TestHostileProvider(t *testing.T) {
	t.Parallel()

	const (
		head = " " + hostile + "\r\nLocation: https://" + hostile + "/\r\nX-Reason: " +
			hostile + "\r\n\r\n"
		certificate = "upstream-unreachable: afakt refused the model provider's certificate"
		untrusted   = ` error="model provider's certificate isn't accepted"`
		silent      = "upstream-unreachable: the model provider gave no answer"
	)

	for _, test := range []struct{ certified, reply, told, logged string }{
		{hostile, "", certificate, untrusted},
		// An error that quotes the reply isn't in the log.
		{providerName, "HTTP/1.1 101" + head, silent, ""},
		{providerName, hostile + head, silent, ""},
	} {
		answer := func(writer http.ResponseWriter, _ *http.Request) {
			conn, _, err := http.NewResponseController(writer).Hijack()
			if err == nil {
				_, _ = io.WriteString(conn, test.reply)
				_ = conn.Close()
			}
		}
		upstream := llmupstreamtest.ServeTLS(t, test.certified, answer)

		checkRefusal(t, upstream, test.told, test.logged)
		// Without roots, no certificate is accepted.
		upstream.Roots = x509.NewCertPool()
		checkRefusal(t, upstream, certificate, untrusted)
	}
}

// The server's own policy refuses a private address, and the agent is told so in words
// of afakt's own. Run connects through the same provider.
func TestRefusedAddress(t *testing.T) {
	t.Parallel()

	upstream := provider()
	strict := upstream.Dial
	upstream.Dial = func(ctx context.Context, family, _ string) (net.Conn, error) {
		return strict(ctx, family, "10.0.0.1:443")
	}
	checkRefusal(t, upstream, "upstream-unreachable: afakt refused the model provider's address",
		` error="refused the address of 10.0.0.1: private address"`)

	// The last one is refused, but not for its address.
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
}
