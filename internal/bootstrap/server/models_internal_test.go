// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package server

import (
	"bufio"
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"go.temporal.io/sdk/client"
	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/adapter/inbound/httpapi"
	"go.tbhb.dev/afakt/internal/adapter/inbound/llmproxy"
	"go.tbhb.dev/afakt/internal/adapter/outbound/egress"
	"go.tbhb.dev/afakt/internal/adapter/outbound/llmlink"
	"go.tbhb.dev/afakt/internal/adapter/outbound/llmupstream"
	"go.tbhb.dev/afakt/internal/adapter/outbound/secretstore/secretstoretest"
	"go.tbhb.dev/afakt/internal/app/llmgateway"
	"go.tbhb.dev/afakt/internal/app/llmprofiles"
	"go.tbhb.dev/afakt/internal/app/secrets"
	app "go.tbhb.dev/afakt/internal/app/workload"
	"go.tbhb.dev/afakt/internal/bootstrap/worker/boottest"
	"go.tbhb.dev/afakt/internal/domain/llmprofile"
	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/secret"
	"go.tbhb.dev/afakt/internal/domain/workload"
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
func standIn(t *testing.T) (chan<- struct{}, llmupstream.Dial, *x509.CertPool) {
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
	dial, roots := serveTLS(t, providerName, answer)

	return next, dial, roots
}

// certify returns the settings of a server with a certificate for name and more, and
// a pool that trusts it.
func certify(test rapid.TB, name string, more ...string) (*tls.Config, *x509.CertPool) {
	test.Helper()

	var template x509.Certificate

	template.DNSNames = append([]string{name}, more...)
	template.NotAfter = time.Now().Add(time.Hour)
	template.Subject.CommonName = name

	key, keyErr := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	der, err := x509.CreateCertificate(rand.Reader, &template, &template, key.Public(), key)

	err = errors.Join(keyErr, err)
	if err != nil {
		test.Fatal(err)
	}

	certificate, err := x509.ParseCertificate(der)
	if err != nil {
		test.Fatal(err)
	}

	config, roots := new(tls.Config), x509.NewCertPool()
	config.Certificates = make([]tls.Certificate, 1)
	pair := &config.Certificates[0]
	pair.Certificate, pair.PrivateKey = [][]byte{der}, key

	roots.AddCert(certificate)

	return config, roots
}

// serveTLS runs a server with a certificate for name. It returns what connects to it
// in place of any address, and a pool that trusts the certificate.
func serveTLS(
	t *testing.T,
	name string,
	answer http.HandlerFunc,
) (llmupstream.Dial, *x509.CertPool) {
	t.Helper()

	config, roots := certify(t, name)
	server := httptest.NewUnstartedServer(answer)
	server.TLS = config

	server.StartTLS()
	t.Cleanup(server.Close)

	return func(ctx context.Context, network, _ string) (net.Conn, error) {
		return new(net.Dialer).DialContext(ctx, network, server.Listener.Addr().String())
	}, roots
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

		answer, err := link.Send(t.Context(), "llm.afakt.internal", strings.NewReader(modelMessage))
		requireOK(t, err)
		t.Cleanup(func() { _ = answer.Body.Close() })

		got := make([]byte, len(start))

		_, err = io.ReadFull(answer.Body, got)
		if err != nil || answer.Status != status || string(got) != start {
			t.Fatalf("got %d %q, %v, want %d %q", answer.Status, got, err, status, start)
		}

		return answer.Body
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

	next, dial, roots := standIn(t)
	ask := supervisor(t, link)
	send, stop := startSignIns(t, &logs, state, values, func(string) {}, dial, roots)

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
	send, stop = startSignIns(t, &logs, state, slow, func(string) {}, dial, roots)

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

func TestRemoteAgentRoundTrip(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()

	recorded, err := os.ReadFile("testdata/claude-code.http")
	requireOK(t, err)

	seen, replies := make(chan string, 2), make(chan string, 2)
	dial, roots := recordProvider(t, providerName, seen, replies)

	for range 2 {
		replies <- "HTTP/1.1 200 OK\r\nContent-Length: 4\r\n\r\nnote"
	}

	logs, err := os.CreateTemp(t.TempDir(), "server-log")
	if err != nil {
		t.Fatal(err)

		return
	}

	t.Cleanup(func() { requireOK(t, logs.Close()) })

	state, values := stateFolder(t), secretstoretest.NewFake(0)
	createProfile(t, state, values)
	send, stop := startSignIns(t, logs, state, values, nil, dial, roots)
	t.Cleanup(func() { requireOK(t, stop()) })

	launch := `{"worker":"beta","harness":"claude","llm_profile":"claude-code:try",` +
		`"image_digest":"sha256:` + strings.Repeat("a", 64) + `","prompt":"- Reply with READY"}`
	status, body := send(
		"POST /api/v1/agent-launch-requests",
		strings.Replace(launch, `"beta"`, `"alpha"`, 1),
	)

	var alpha workload.AgentResult

	requireOK(t, json.Unmarshal([]byte(body), &alpha))

	if status != http.StatusAccepted {
		t.Fatalf("first launch: %d %s", status, body)
	}

	status, body = send("POST /api/v1/agent-launch-requests", launch)

	if status != http.StatusAccepted {
		t.Errorf("agent launch got %d %s", status, body)
	}

	logged, err := os.ReadFile(logs.Name())
	requireOK(t, err)

	accepted := regexp.MustCompile(`temporal=(\S+) namespace=(\S+) launch_id=(\w+) worker=beta`)
	fields := accepted.FindStringSubmatch(string(logged))
	socket := regexp.MustCompile(`\baddress=(/\S+)`).FindSubmatch(logged)

	if len(fields) == 0 || len(socket) == 0 {
		t.Fatal("the server log lacks the Temporal or Unix listener address")
	}

	var opts client.Options

	opts.HostPort, opts.Namespace = fields[1], fields[2]

	conn, err := client.DialContext(ctx, opts)
	if err != nil {
		t.Fatal(err)

		return
	}

	t.Cleanup(conn.Close)

	beta := fields[3]

	pending := "GET /api/v1/agent-launches/" + alpha.LaunchID + "/result"
	if status, body = send(
		pending,
		"",
	); status != http.StatusAccepted ||
		!strings.Contains(body, `"outcome":"running"`) {
		t.Fatalf("pending launch: %d %s", status, body)
	}

	cutResultRead(ctx, t, string(socket[1]), pending)

	release := make(chan struct{}, 1)
	defer close(release)

	for _, name := range []string{"alpha", "beta"} {
		boottest.PollAgent(t, conn, name, remoteRunner(state, string(recorded), name, release))
	}

	betaBody := readRemoteAgent(ctx, t, conn, send, beta, "beta")

	release <- struct{}{}
	alphaBody := readRemoteAgent(ctx, t, conn, send, alpha.LaunchID, "alpha")

	logged, err = os.ReadFile(logs.Name())
	requireOK(t, err)
	checkRemoteHistory(ctx, t, conn, beta, string(logged)+alphaBody+betaBody)

	for range 2 {
		if !strings.Contains(<-seen, "Authorization: Bearer "+routeValue+"\r\n") {
			t.Error("the provider didn't get the substituted credential")
		}
	}
}

func checkRemoteHistory(ctx context.Context, t *testing.T, conn client.Client, beta, text string) {
	t.Helper()

	events := conn.GetWorkflowHistory(ctx, "agent-launch/"+beta, "", false, 0)
	if !events.HasNext() {
		t.Fatal("the accepted workflow has no history")
	}

	event, err := events.Next()
	requireOK(t, err)

	start := event.GetWorkflowExecutionStartedEventAttributes()
	executionLimit := start.GetWorkflowExecutionTimeout().AsDuration()

	if start.GetTaskQueue().GetName() != "agents/beta" ||
		start.GetWorkflowType().GetName() != "AgentLauncher" ||
		executionLimit != 8*time.Minute || start.GetRetryPolicy() != nil {
		t.Fatal("Temporal recorded different start options")
	}

	text += event.String()
	for events.HasNext() {
		event, err = events.Next()
		requireOK(t, err)

		text += event.String()
	}

	if strings.Contains(text, routeValue) {
		t.Error("the provider credential left the gateway")
	}
}

// cutResultRead drops a Unix HTTP connection while the workflow is still queued.
func cutResultRead(ctx context.Context, t *testing.T, socket, request string) {
	t.Helper()

	peer, err := new(net.Dialer).DialContext(ctx, unixNetwork, socket)
	if err != nil {
		t.Fatal(err)

		return
	}

	_, err = fmt.Fprintf(peer, "%s HTTP/1.1\r\nHost: localhost\r\n\r\n", request)
	requireOK(t, errors.Join(err, peer.Close()))
}

func remoteRunner(state, recorded, name string, release <-chan struct{}) app.RunMain {
	link := llmlink.New(func(ctx context.Context) (net.Conn, error) {
		return new(net.Dialer).DialContext(ctx, unixNetwork, filepath.Join(state, "link.sock"))
	}, "workload", "claude-code:try", func(context.Context) {})

	return func(ctx context.Context, opts workload.LocalOptions, argv []string, stdout, stderr io.Writer) (string, int, error) {
		if name == "alpha" {
			<-release
		}

		if opts.Image != workload.PrivateImage+"@sha256:"+strings.Repeat("a", 64) ||
			opts.LLMProfile != "claude-code:try" || strings.Join(argv, " ") != "claude -p -- - Reply with READY" {
			return "", -1, workload.ErrInvalidLaunch
		}

		answer, err := link.Send(ctx, llmproxy.Name, strings.NewReader(recorded))
		if err != nil {
			return "", -1, fmt.Errorf("replay Claude request: %w", err)
		}

		_, outErr := io.WriteString(stdout, name+"\n")
		_, errErr := io.Copy(stderr, answer.Body)

		return "workload-" + name, 0, errors.Join(outErr, errErr, answer.Body.Close())
	}
}

func readRemoteAgent(
	ctx context.Context,
	t *testing.T,
	conn client.Client,
	send func(string, string) (int, string),
	id, name string,
) string {
	t.Helper()

	requireOK(t, conn.GetWorkflow(ctx, "agent-launch/"+id, "").Get(ctx, nil))
	status, body := send("GET /api/v1/agent-launches/"+id+"/result", "")

	var result workload.AgentResult

	requireOK(t, json.Unmarshal([]byte(body), &result))

	want := workload.AgentResult{
		LaunchID: id, Worker: name, WorkloadID: "workload-" + name, Stdout: name + "\n",
		Stderr: "note", Outcome: "succeeded", ExitCode: new(int), Reason: "",
	}
	if status != http.StatusOK || !reflect.DeepEqual(result, want) {
		t.Fatalf("%s result: %d %s", name, status, body)
	}

	return body
}

// A locked database fails one request in words of its own, and the next one after the
// lock works at once.
func TestModelRequestsWithLockedDatabase(t *testing.T) {
	t.Parallel()

	var logs bytes.Buffer

	ctx, state, values := t.Context(), stateFolder(t), secretstoretest.NewFake(0)
	createProfile(t, state, values)

	next, dial, roots := standIn(t)
	ask := supervisor(t, filepath.Join(state, "link.sock"))
	_, stop := startSignIns(t, &logs, state, values, nil, dial, roots)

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
	t *testing.T, dial llmupstream.Dial, roots *x509.CertPool, requests *httpapi.Requests,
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

	gateway := newGateway(log, llmprofiles.New(store, store, service), dial, roots)
	t.Cleanup(startModels(t.Context(), log, cfg, gateway, requests,
		newOwnFiles(log), httpapi.Checks{}))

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
	config.ServerName, config.RootCAs = llmproxy.Name, x509.NewCertPool()
	config.RootCAs.AppendCertsFromPEM(authority.CertificatePEM())

	return func(message string) *http.Response {
		t.Helper()

		tunnel, err := proxy.Connect(t.Context(), llmproxy.Name, 443)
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
	dial, roots := serveTLS(t, providerName, answer)
	ask := harness(t, serveModels(t, dial, roots, new(httpapi.Requests)), "claude-code:try")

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

	next, dial, roots := standIn(t)
	ask := supervisor(t, serveModels(t, dial, roots, &requests))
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
	gateway := newGateway(log, llmprofiles.New(store, store, service), dialPublic, nil)

	request.Record.Name, request.Record.Type = "claude", secret.ClaudeCodeOAuthToken
	request.Record.ProjectID, request.Actor, request.SkipCheck = defaultProject, "tester", true
	request.Value = port.NewSecretValue([]byte(routeValue))
	saved, done := make(chan error, 1), make(chan error, 1)

	go func() { _, err := creator.Create(ctx, request); saved <- err }()

	<-values.started

	go func() {
		done <- runServer(ctx, log, cfg, store, nil, service, creator, nil, gateway,
			newOwnFiles(nil), nil)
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

	next, dial, roots := standIn(t)
	ask := supervisor(t, link)
	send, stop := startSignIns(t, &logs, state, values, nil, dial, roots)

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

	send, stop = startSignIns(t, &logs, state, values, nil, dial, roots)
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

		gateway, checks := newGateway(log, nil, dialPublic, nil), httpapi.Checks{}
		stop := startModels(t.Context(), log, cfg, gateway, new(httpapi.Requests),
			newOwnFiles(log), checks)

		_, err := os.Lstat(test.link)
		if err == nil || !strings.Contains(logs.String(), test.warning) ||
			(logs.Len() == 0) != (test.warning == "") {
			t.Errorf("%s: socket %v, log %q, want %q", name, err, &logs, test.warning)
		}

		if name == "long path" {
			checkLongPathLog(t, logs.String(), test.link)
		}

		check, hasCheck := checks[modelCheck]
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

// checkRefusal sends a request through the gateway, and expects exactly this text for
// the agent and this error in the log.
func checkRefusal(t *testing.T, dial llmupstream.Dial, roots *x509.CertPool, told, logged string) {
	t.Helper()

	var logs bytes.Buffer

	answer, log := httptest.NewRecorder(), slog.New(slog.NewTextHandler(&logs, nil))
	forwarder := llmgateway.NewForwarder(llmupstream.New(dial, roots), log,
		providerTimeout(faults.LogReporter{Log: log}))
	forwarder.Forward(
		t.Context(), answer, strings.NewReader(modelMessage), routeValue, llmgateway.Binding{
			Scope: port.ModelScope{
				WorkloadID: "workload", SecretID: "secret", SecretVersion: 1, Host: "",
			},
			Profile: llmprofile.Ref{Provider: llmprofile.ClaudeCode, Name: "try"},
		},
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
		dial, roots := serveTLS(t, test.certified, answer)

		checkRefusal(t, dial, roots, test.told, test.logged)
		// Without roots, no certificate is accepted.
		checkRefusal(t, dial, x509.NewCertPool(), certificate, untrusted)
	}
}

func TestRefusedAddress(t *testing.T) {
	t.Parallel()

	checkRefusal(t, func(ctx context.Context, network, _ string) (net.Conn, error) {
		return dialPublic(ctx, network, "10.0.0.1:443")
	}, nil, "upstream-unreachable: afakt refused the model provider's address",
		` error="refused the address of 10.0.0.1: private address"`)
}

func TestDialPublic(t *testing.T) {
	t.Parallel()

	// The last one is refused, but not for its address.
	for address, want := range map[string]string{
		"no-port": "dial", "127.0.0.1:https": "dial",
		"127.0.0.1:443":      "refused the address of 127.0.0.1: loopback address",
		"afakt.internal:443": egress.ErrDenied.Error(),
	} {
		conn, err := dialPublic(t.Context(), "tcp", address)
		if conn != nil || err == nil || !strings.HasPrefix(err.Error(), want) {
			t.Errorf("%s: %v, want %q", address, err, want)
		}
	}
}

const providerLimit = 4*time.Minute + 45*time.Second

type modelTest interface {
	rapid.TB
	Context() context.Context
}

type preparedModel struct {
	io.Reader

	delay time.Duration
}

func (m *preparedModel) Read(data []byte) (int, error) {
	time.Sleep(m.delay)
	m.delay = 0

	return m.Reader.Read(data) //nolint:wrapcheck // A reader's errors pass unchanged.
}

type modelTrial struct {
	gateway *llmgateway.Forwarder
	logs    bytes.Buffer
	reports []faults.Report
}

func (m *modelTrial) Report(_ context.Context, report faults.Report) {
	m.reports = append(m.reports, report)
}

func newModelTrial(dial llmupstream.Dial, roots *x509.CertPool) *modelTrial {
	trial := new(modelTrial)
	log := slog.New(slog.NewTextHandler(&trial.logs, nil))
	client := llmupstream.New(dial, roots)
	trial.gateway = llmgateway.NewForwarder(client, log, providerTimeout(trial))

	return trial
}

//nolint:nonamedreturns // Recovery records whether the HTTP handler aborted.
func (m *modelTrial) ask(
	ctx context.Context, answer *httptest.ResponseRecorder, prepare time.Duration,
) (cut bool) {
	defer func() {
		if failure := recover(); failure != nil {
			//nolint:err113,errorlint // The HTTP handler panics with the bare sentinel.
			cut = failure == http.ErrAbortHandler
			if !cut {
				panic(failure)
			}
		}
	}()

	message := &preparedModel{strings.NewReader(modelMessage), prepare}
	m.gateway.Forward(ctx, answer, message, routeValue, llmgateway.Binding{
		Scope: port.ModelScope{
			WorkloadID: "workload", SecretID: "secret", SecretVersion: 1, Host: "",
		},
		Profile: llmprofile.Ref{Provider: llmprofile.ClaudeCode, Name: "deadline"},
	})

	return false
}

type watchedModelConn struct {
	net.Conn

	closed func()
}

func (c watchedModelConn) Close() error {
	err := c.Conn.Close()
	c.closed()

	return err //nolint:wrapcheck // A connection's errors pass unchanged.
}

func providerPipe(config *tls.Config, serve func(*tls.Conn)) net.Conn {
	near, far := net.Pipe()

	go func() {
		defer func() { _ = far.Close() }()

		serve(tls.Server(far, config))
	}()

	return near
}

func drainModel(conn *tls.Conn) bool {
	request, err := http.ReadRequest(bufio.NewReader(conn))
	if err != nil {
		return false
	}

	_, err = io.Copy(io.Discard, request.Body)

	return errors.Join(err, request.Body.Close()) == nil
}

func silentModel(ctx context.Context, conn *tls.Conn, state string, closed <-chan struct{}) {
	switch state {
	case "handshake":
	case "write":
		_ = conn.HandshakeContext(ctx)
	default:
		if !drainModel(conn) {
			return
		}

		if state == "partial head" {
			_, _ = io.WriteString(conn, "HTTP/1.1 200 OK\r\nX-Provider: "+hostile+"\r\n")
		}
	}

	<-closed
}

func (m *modelTrial) checkTimeout(
	test rapid.TB, answer *httptest.ResponseRecorder, cut bool, detected time.Time,
) {
	test.Helper()

	const body = `{"type":"error","error":{"type":"api_error","message":"afakt LLM gateway: upstream-timeout: ` +
		`the model provider didn't start its answer in time"}}`

	head := answer.Header()

	code := head.Get("Afakt-Llm-Gateway-Error")
	if answer.Code != http.StatusGatewayTimeout || answer.Body.String() != body+"\n" ||
		code != "upstream-timeout" || head.Get("Content-Type") != "application/json" ||
		head.Get("X-Should-Retry")+head.Get("Retry-After") != "" {
		test.Errorf("answer %d %v %q", answer.Code, head, answer.Body)
	}

	if !strings.Contains(m.logs.String(), "status=504 reason=upstream-timeout outcome=refused") {
		test.Errorf("request log: %s", &m.logs)
	}

	want := faults.Report{
		Fault: faults.ProviderUnreachable, Subject: "model provider", State: faults.Unresolved,
		Since: detected, Tries: 1, Source: "llmgateway.forward",
		LastError: "no response head within the time limit",
	}
	if cut || len(m.reports) != 1 || m.reports[0] != want {
		test.Errorf("cut %v, reports %v, want %v", cut, m.reports, want)
	}
}

func (m *modelTrial) checkNext(test modelTest) {
	test.Helper()

	answer, count := httptest.NewRecorder(), len(m.reports)

	cut := m.ask(test.Context(), answer, 0)
	if cut || answer.Code != http.StatusOK || answer.Body.String() != "ok" ||
		len(m.reports) != count {
		test.Errorf("next answer %d %q, reports %v", answer.Code, answer.Body, m.reports)
	}
}

// checkSilentProvider also sends a later request through the same forwarder.
func checkSilentProvider(test modelTest, prepare, leave time.Duration, state string) {
	test.Helper()

	const recovery = "HTTP/1.1 200 OK\r\nContent-Length: 2\r\nConnection: close\r\n\r\nok"

	config, roots := certify(test, providerName)

	dials, closed := 0, make(chan struct{})
	peerCtx := test.Context()
	silence := func(peer *tls.Conn) { silentModel(peerCtx, peer, state, closed) }
	dial := func(context.Context, string, string) (net.Conn, error) {
		dials++
		if dials == 1 {
			conn := providerPipe(config, silence)

			return watchedModelConn{conn, sync.OnceFunc(func() { close(closed) })}, nil
		}

		return providerPipe(config, func(peer *tls.Conn) {
			if drainModel(peer) {
				_, _ = io.WriteString(peer, recovery)
			}
		}), nil
	}
	trial := newModelTrial(dial, roots)

	ctx, cancel := context.WithTimeout(test.Context(), leave)
	defer cancel()

	answer, start := httptest.NewRecorder(), time.Now()

	cut := trial.ask(ctx, answer, prepare)
	if took := time.Since(start); took != min(leave, providerLimit) || dials != 1 {
		test.Fatalf("%s after %v of preparation: took %v, dials %d", state, prepare, took, dials)
	}

	if leave > providerLimit {
		trial.checkTimeout(test, answer, cut, start.Add(providerLimit))
	} else if !cut || len(trial.reports) != 0 {
		test.Errorf("caller left: cut %v, reports %v", cut, trial.reports)
	}

	select {
	case <-closed:
	case <-time.After(time.Second):
		test.Fatal("the provider connection stayed open")
	}

	trial.checkNext(test)
}

func TestSilentProvider(t *testing.T) {
	t.Parallel()

	states := []string{"handshake", "write", "no head", "partial head"}
	for _, state := range states {
		t.Run(state, func(t *testing.T) {
			t.Parallel()

			for _, leave := range []time.Duration{3 * time.Minute, 5 * time.Minute} {
				synctest.Test(
					t,
					func(t *testing.T) { checkSilentProvider(t, 2*time.Minute, leave, state) },
				)
			}
		})
	}

	rapid.Check(t, func(run *rapid.T) {
		prepare := rapid.IntRange(0, 120).Draw(run, "prepare")
		leave := rapid.OneOf(rapid.IntRange(prepare+1, 284), rapid.IntRange(286, 300)).
			Draw(run, "caller deadline")
		state := rapid.SampledFrom(states).Draw(run, "blocked phase")
		prep, limit := time.Duration(prepare)*time.Second, time.Duration(leave)*time.Second

		rapid.SyncTest(run, func(run *rapid.T) {
			checkSilentProvider(run, prep, limit, state)
		})
	})
}

func slowModel(peer *tls.Conn, delay int, gaps []int) {
	if !drainModel(peer) {
		return
	}

	time.Sleep(time.Duration(delay) * time.Second)

	_, _ = io.WriteString(peer, "HTTP/1.1 200 OK\r\nTransfer-Encoding: chunked\r\n\r\n1\r\nx\r\n")

	if len(gaps) == 0 {
		_, _ = peer.Read(make([]byte, 1))

		return
	}

	for _, gap := range gaps {
		time.Sleep(time.Duration(gap) * time.Second)

		_, _ = io.WriteString(peer, "1\r\nx\r\n")
	}

	_, _ = io.WriteString(peer, "0\r\n\r\n")
}

func checkSlowAnswer(test modelTest, prepare, head int, gaps []int) {
	test.Helper()

	config, roots := certify(test, providerName)
	dial := func(context.Context, string, string) (net.Conn, error) {
		return providerPipe(
			config,
			func(peer *tls.Conn) { slowModel(peer, head-prepare, gaps) },
		), nil
	}

	trial := newModelTrial(dial, roots)
	answer, start := httptest.NewRecorder(), time.Now()
	cut := trial.ask(test.Context(), answer, time.Duration(prepare)*time.Second)

	want, elapsed, outcome := strings.Repeat("x", 1+len(gaps)), head, "ok"
	for _, gap := range gaps {
		elapsed += gap
	}

	stalls := len(gaps) == 0
	if stalls {
		want, elapsed, outcome = "x", head+300, "cut-upstream"
	}

	if took := time.Since(start); cut != stalls || took != time.Duration(elapsed)*time.Second ||
		answer.Code != http.StatusOK || answer.Body.String() != want || len(trial.reports) != 0 ||
		!strings.Contains(trial.logs.String(), "outcome="+outcome) {
		test.Errorf("answer %d %q after %v, cut %v, reports %v, log %s",
			answer.Code, answer.Body, took, cut, trial.reports, &trial.logs)
	}
}

func TestSlowAnswers(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) { checkSlowAnswer(t, 120, 284, []int{299}) })
	synctest.Test(t, func(t *testing.T) { checkSlowAnswer(t, 20, 20, nil) })

	rapid.Check(t, func(r *rapid.T) {
		prepare := rapid.IntRange(0, 120).Draw(r, "prepare")
		head := rapid.IntRange(prepare, 284).Draw(r, "head")
		gaps := rapid.SliceOfN(rapid.IntRange(0, 299), 1, 5).Draw(r, "gaps")
		rapid.SyncTest(r, func(r *rapid.T) { checkSlowAnswer(r, prepare, head, gaps) })
	})
}

func checkEarlyReply(t *testing.T, prepare, elapsed time.Duration, dials, status int, code string) {
	t.Helper()

	synctest.Test(t, func(t *testing.T) {
		attempts := 0
		dial := func(context.Context, string, string) (net.Conn, error) {
			attempts++

			time.Sleep(10 * time.Second)

			return nil, os.ErrDeadlineExceeded
		}
		trial := newModelTrial(dial, nil)

		for attempt := 1; attempt <= 2; attempt++ {
			answer, start := httptest.NewRecorder(), time.Now()
			cut := trial.ask(t.Context(), answer, prepare)
			head := answer.Header()

			if took := time.Since(start); cut || took != elapsed || answer.Code != status ||
				head.Get(
					"Afakt-Llm-Gateway-Error",
				) != code || len(trial.reports) != 0 || attempts != dials*attempt {
				t.Errorf("answer %d %v after %v, dials %d, reports %v",
					answer.Code, head, took, attempts, trial.reports)
			}
		}
	})
}

func TestNoTimeLeft(t *testing.T) {
	t.Parallel()

	for _, prepare := range []time.Duration{providerLimit, providerLimit + time.Second} {
		checkEarlyReply(t, prepare, prepare, 0, http.StatusRequestTimeout, "request-timeout")
	}
}

func TestFailedDials(t *testing.T) {
	t.Parallel()

	checkEarlyReply(t, 0, 10*time.Second, 1, http.StatusBadGateway, "upstream-unreachable")
}
