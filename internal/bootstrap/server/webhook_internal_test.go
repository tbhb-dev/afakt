// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package server

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/v2"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/nats-io/nats.go/jetstream"

	natsserver "github.com/nats-io/nats-server/v2/server"
	natsgo "github.com/nats-io/nats.go"

	eventsv1 "go.tbhb.dev/afakt/api/events/v1"
	"go.tbhb.dev/afakt/internal/config"
	"go.tbhb.dev/afakt/internal/support/wirecheck"
)

const pullRequestCommit = "6dcb09b5b57875f334f61aebed695e2e4193db5e"

// webhookKey signs the webhooks of these tests.
const webhookKey = "test"

// marked is in each text of pullRequest that a stranger can write.
const marked = "text-of-a-stranger-7c1f"

const pullRequest = `{"action":"opened","number":42,"repository":{"id":1296269},` +
	`"installation":{"id":12345678},"sender":{"login":"` + marked + `"},"pull_request":{` +
	`"title":"` + marked + `","body":"` + marked + `","user":{"login":"` + marked + `"},` +
	`"head":{"ref":"` + marked + `","sha":"` + pullRequestCommit + `"},` +
	`"updated_at":"2026-01-15T09:30:00Z"}}`

const localIP = "127.0.0.1"

// served is a server that runs, with the addresses of its API and of its webhook route.
type served struct {
	api, webhooks string

	done   chan error
	cancel context.CancelFunc
}

func (s served) stop(t *testing.T) {
	t.Helper()
	s.cancel()
	requireOK(t, <-s.done)
}

// webhookLog passes on the address of the webhook's listener.
type webhookLog struct {
	slog.Handler

	addresses chan string
}

func (l webhookLog) Handle(ctx context.Context, record slog.Record) error {
	if record.Message == "listening for webhooks" {
		record.Attrs(func(attr slog.Attr) bool {
			if attr.Key == "address" {
				l.addresses <- attr.Value.String()
			}

			return true
		})
	}

	return l.Handler.Handle(ctx, record) //nolint:wrapcheck // The handler's own error.
}

func (l webhookLog) WithAttrs(attrs []slog.Attr) slog.Handler {
	return webhookLog{l.Handler.WithAttrs(attrs), l.addresses}
}

// serve starts the server with the webhook's key, and with its route on a free port.
func serve(t *testing.T, cfg config.Config, handler slog.Handler) served {
	t.Helper()

	cfg.Server.WebhookAddress = localIP
	cfg.WebhookSecretFile = filepath.Join(t.TempDir(), "webhook-secret")
	requireOK(t, os.WriteFile(cfg.WebhookSecretFile, []byte(webhookKey), 0o600))

	addresses, webhooks := make(chan string, 2), make(chan string, 1) // TCP, and a socket.
	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)

	server := served{api: "", webhooks: "", done: make(chan error, 1), cancel: cancel}
	log := slog.New(webhookLog{listenerLog{handler, addresses}, webhooks})

	go func() { server.done <- Run("")(ctx, log, cfg) }()

	for server.api == "" || server.webhooks == "" {
		select {
		case address := <-addresses:
			if address != cfg.Server.Socket {
				server.api = address
			}
		case server.webhooks = <-webhooks:
		case err := <-server.done:
			t.Fatal("the server didn't start:", err)
		case <-time.After(time.Minute):
			t.Fatal("no listener")
		}
	}

	return server
}

func sign(key, body string) string {
	mac := hmac.New(sha256.New, []byte(key))
	_, _ = mac.Write([]byte(body))

	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

// deliver sends a pull_request webhook as GitHub does, and returns the status.
func deliver(t *testing.T, address, delivery, body, signature string) int {
	t.Helper()

	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost,
		"http://localhost/webhooks/github", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)

		return 0
	}

	req.Header.Set("X-Github-Event", "pull_request")
	req.Header.Set("X-Github-Delivery", delivery)

	if signature != "" {
		req.Header.Set("X-Hub-Signature-256", signature)
	}

	resp, err := clientTransport(t, "tcp", address).RoundTrip(req)
	if err != nil {
		t.Fatal(err)

		return 0
	}

	requireOK(t, resp.Body.Close())

	return resp.StatusCode
}

// startBroker starts a NATS server with JetStream, and returns it with its stream of
// external events, which the caller's server makes.
func startBroker(t *testing.T) (string, func() jetstream.Stream) {
	t.Helper()

	var opts natsserver.Options

	opts.Host, opts.Port, opts.NoSigs = localIP, natsserver.RANDOM_PORT, true
	opts.JetStream, opts.StoreDir = true, t.TempDir()
	broker, err := natsserver.NewServer(&opts)
	requireOK(t, err)

	go broker.Start()

	t.Cleanup(func() {
		broker.Shutdown()
		broker.WaitForShutdown()
	})

	if !broker.ReadyForConnections(10 * time.Second) {
		t.Fatal("NATS isn't ready")
	}

	conn, err := natsgo.Connect(broker.ClientURL())
	requireOK(t, err)
	t.Cleanup(conn.Close)
	client, err := jetstream.New(conn)
	requireOK(t, err)

	return broker.ClientURL(), func() jetstream.Stream {
		stream, err := client.Stream(t.Context(), "AFAKT_EXTERNAL_EVENTS")
		requireOK(t, err)

		return stream
	}
}

// Only signed webhooks leave an event, one for each delivery, with no text of a stranger.
func TestPullRequestWebhook(t *testing.T) {
	t.Parallel()

	cfg := listenerConfig(localIP, "")
	cfg.Folders.Store = stateFolder(t)

	var stream func() jetstream.Stream

	cfg.NATSURL, stream = startBroker(t)

	server := serve(t, cfg, slog.Default().Handler())
	defer server.stop(t)

	address := server.webhooks

	signed := sign(webhookKey, pullRequest)
	changed := strings.Replace(pullRequest, `"number":42`, `"number":43`, 1)

	for name, status := range map[string]int{
		"no signature":   deliver(t, address, "forged", pullRequest, ""),
		"another secret": deliver(t, address, "forged", pullRequest, sign("guess", pullRequest)),
		"changed byte":   deliver(t, address, "forged", changed, signed),
	} {
		if status != http.StatusUnauthorized {
			t.Error(name, status)
		}
	}

	if count := stream().CachedInfo().State.Msgs; count != 0 {
		t.Fatal("forged webhooks left events:", count)
	}

	for range 2 {
		if status := deliver(t, address, "72d3162e", pullRequest, signed); status != 202 {
			t.Fatal("a signed webhook gets", status)
		}
	}

	bare := `{"number":7,"repository":{"id":9},"pull_request":{"head":{"sha":"` +
		pullRequestCommit + `"}}}`
	if status := deliver(t, address, "bare", bare, sign(webhookKey, bare)); status != 202 {
		t.Fatal("a signed webhook without an app gets", status)
	}

	if count := stream().CachedInfo().State.Msgs; count != 2 {
		t.Fatal("two deliveries, and one of them twice, left", count, "events")
	}

	checkEvent(t, stream(), 1, "afakt.external.github.1296269.pull", "72d3162e",
		`{"kind":"pull","id":"42","repositoryID":"1296269","installationID":"12345678",`+
			`"version":"`+pullRequestCommit+`","changedAt":"2026-01-15T09:30:00Z"}`)
	checkEvent(t, stream(), 2, "afakt.external.github.9.pull", "bare",
		`{"kind":"pull","id":"7","repositoryID":"9","version":"`+pullRequestCommit+`"}`)
}

// checkEvent compares a whole message of the stream, so that nothing else can be in it.
func checkEvent(
	t *testing.T, stream jetstream.Stream, seq uint64, subject, delivery, data string,
) {
	t.Helper()

	message, err := stream.GetMsg(t.Context(), seq)
	if err != nil {
		t.Fatal(err)

		return
	}

	checker, err := wirecheck.New(eventsv1.Schemas)
	requireOK(t, err)
	decoded, err := wirecheck.Decode[map[string]any](checker, "ExternalPullChanged", message.Data)
	requireOK(t, err)

	arrived, _ := decoded["time"].(string)
	received, err := time.Parse(time.RFC3339, arrived)
	requireOK(t, err)

	want := `{"specversion":"1.0","id":"github:` + delivery + `","source":"https://github.com",` +
		`"type":"dev.afakt.external.pull.changed","time":"` + arrived + `","data":` + data + `}`

	var expected map[string]any

	requireOK(t, json.Unmarshal([]byte(want), &expected))

	if message.Subject != subject || !reflect.DeepEqual(decoded, expected) ||
		time.Since(received).Abs() > time.Minute || strings.Contains(string(message.Data), marked) {
		t.Errorf("%s: %s, want %s", message.Subject, message.Data, want)
	}
}

// apiRoutes returns each pattern in the API's code, so that a route that a later change adds
// is in it too.
func apiRoutes(t *testing.T) []string {
	t.Helper()

	files, _ := filepath.Glob("internal/adapter/inbound/httpapi/*.go")

	var source []byte

	for _, file := range files {
		data, err := os.ReadFile(filepath.Clean(file))
		requireOK(t, err)

		if !strings.HasSuffix(file, "_test.go") {
			source = append(source, data...)
		}
	}

	literal := regexp.MustCompile(`"(?:(?:GET|POST|PUT|PATCH|DELETE) )?/[^" ]*"`)

	return literal.FindAllString(string(source), -1)
}

// Safety: the webhook's address has no route but the webhook's, and no other address of the
// server has that one.
func TestWebhookAddressHasOneRoute(t *testing.T) {
	t.Parallel()

	cfg := listenerConfig(localIP, filepath.Join(socketFolder(t), "s"))
	cfg.Folders.Store = stateFolder(t)
	cfg.Server.WebOrigin, cfg.Server.WebAddresses = "http://afakt.localhost", []string{localIP}

	server := serve(t, cfg, slog.Default().Handler())
	defer server.stop(t)

	routes := apiRoutes(t)
	if len(routes) < 20 {
		t.Fatal("the list of routes is too short", routes)
	}

	ask := caller(t, "tcp", server.webhooks)
	refused := func(where string, ask func(string, string) (int, string), target string) {
		t.Helper()

		status, body := ask(target, "")
		if status != http.StatusBadRequest && status != http.StatusNotFound &&
			status != http.StatusMethodNotAllowed {
			t.Errorf("%s at %s: %d %s", target, where, status, body)
		}
	}

	others := []string{
		`"/healthz"`,
		`"/readyz"`,
		`"/"`,
		`"/assets/app.js"`,
		`"GET /webhooks/github"`,
	}
	for _, pattern := range append(routes, others...) {
		method, path, named := strings.Cut(strings.Trim(pattern, `"`), " ")
		if !named {
			method, path = http.MethodGet, method
		}

		if method+path != "POST/webhooks/github" {
			path = regexp.MustCompile(`\{[^}]*\}`).ReplaceAllString(path, "x")
			refused("the webhook's address", ask, method+" "+path)
		}
	}

	const hook = "POST /webhooks/github"

	refused("the API's port", caller(t, "tcp", server.api), hook)
	refused("the socket", caller(t, unixNetwork, cfg.Server.Socket), hook)

	refusesOptions(t, server.webhooks)
}

// refusesOptions expects 400 for OPTIONS *, which net/http answers with 200 by itself.
func refusesOptions(t *testing.T, address string) {
	t.Helper()

	var dialer net.Dialer

	conn, err := dialer.DialContext(t.Context(), "tcp", address)
	if err != nil {
		t.Fatal(err)

		return
	}

	defer func() { _ = conn.Close() }()

	_, err = io.WriteString(conn, "OPTIONS * HTTP/1.1\r\nHost: a\r\n\r\n")
	requireOK(t, errors.Join(err, conn.SetReadDeadline(time.Now().Add(4*time.Second))))

	line := make([]byte, len("HTTP/1.1 400"))

	_, err = io.ReadFull(conn, line)
	if err != nil || string(line) != "HTTP/1.1 400" {
		t.Errorf("OPTIONS * gets %q, %v", line, err)
	}
}

// Safety: without webhook_address, the server opens no listener for webhooks, so a taken
// webhook_port doesn't matter.
func TestNoWebhookAddress(t *testing.T) {
	t.Parallel()

	var listen net.ListenConfig

	taken, err := listen.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)

		return
	}

	defer func() { _ = taken.Close() }()

	address, ok := taken.Addr().(*net.TCPAddr)
	if !ok {
		t.Fatal("no port")

		return
	}

	cfg := listenerConfig(localIP, "")
	cfg.Folders.Store = stateFolder(t)
	cfg.Server.WebhookPort = uint16(address.Port) // #nosec G115 -- A TCP port fits.

	var logs bytes.Buffer

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	addresses, done := make(chan string, 1), make(chan error, 1)
	log := slog.New(listenerLog{slog.NewTextHandler(&logs, nil), addresses})

	go func() { done <- Run("")(ctx, log, cfg) }()

	select {
	case <-addresses:
	case err := <-done:
		t.Fatal("the server didn't start:", err)
	}

	cancel()
	requireOK(t, <-done)

	// The text handler quotes a message with a blank, which each other listener's has.
	listeners := regexp.MustCompile(`msg="?listening`).FindAllString(logs.String(), -1)
	if len(listeners) != 1 {
		t.Error("expected the API's listener alone:", &logs)
	}
}

// trickle sends a header that never ends to address, one byte each second, and connects
// again after each end, until ctx ends. It counts the connections that write now, and those
// that the server closed.
func trickle(ctx context.Context, address string, writing, closed *atomic.Int64) {
	const head = "POST /webhooks/github HTTP/1.1\r\nHost: a\r\nX-Slow: a"

	var dialer net.Dialer

	dialer.Timeout = time.Second

	for ctx.Err() == nil {
		conn, err := dialer.DialContext(ctx, "tcp", address)
		if err != nil {
			select {
			case <-ctx.Done():
			case <-time.After(100 * time.Millisecond):
			}

			continue
		}

		writing.Add(1)

		if trickleOn(ctx, conn, head) {
			closed.Add(1)
		}

		writing.Add(-1)

		_ = conn.Close()
	}
}

// trickleOn writes head to conn, one byte each second and then its last one for ever. It
// returns true once the server closes conn, and false once ctx ends.
func trickleOn(ctx context.Context, conn net.Conn, head string) bool {
	for sent := 0; ctx.Err() == nil; sent++ {
		_, err := conn.Write([]byte{head[min(sent, len(head)-1)]})
		// The wait for an end of the connection is also the second between two bytes.
		err = errors.Join(err, conn.SetReadDeadline(time.Now().Add(time.Second)))
		if err == nil {
			_, err = conn.Read(make([]byte, 1))
		}

		if !errors.Is(err, os.ErrDeadlineExceeded) {
			return true
		}
	}

	return false
}

// Liveness: the API answers while a thousand clients each send one byte every second, and a
// signed webhook gets through once they're gone. It needs real sockets and net/http's
// deadlines, so it waits in real time.
func TestSlowWebhookClients(t *testing.T) {
	t.Parallel()

	cfg := listenerConfig(localIP, "")
	cfg.Folders.Store = stateFolder(t)
	cfg.NATSURL, _ = startBroker(t)

	server := serve(t, cfg, slog.Default().Handler())
	defer server.stop(t)

	ctx, leave := context.WithCancel(t.Context())

	var (
		clients         sync.WaitGroup
		writing, closed atomic.Int64
	)

	defer clients.Wait()
	defer leave()

	for range 1000 {
		clients.Go(func() { trickle(ctx, server.webhooks, &writing, &closed) })
	}

	// Closed ones show that the server accepted them, and the others still press on it.
	for deadline := time.Now().Add(30 * time.Second); closed.Load() < 100 || writing.Load() < 100; {
		if time.Now().After(deadline) {
			t.Fatal("closed", closed.Load(), "and writing", writing.Load())
		}

		<-time.After(10 * time.Millisecond)
	}

	status, body := caller(t, "tcp", server.api)("GET /api/v1/health", "")
	if status != http.StatusOK || !strings.Contains(body, `"nats":true`) {
		t.Error("the API answers", status, body)
	}

	leave()
	clients.Wait()

	signed := sign(webhookKey, pullRequest)
	deadline := time.Now().Add(30 * time.Second)

	for deliver(t, server.webhooks, "after-slow", pullRequest, signed) != http.StatusAccepted {
		if time.Now().After(deadline) {
			t.Fatal("no signed webhook gets through")
		}

		<-time.After(100 * time.Millisecond)
	}
}

// flood sends webhooks without a valid signature to address until ctx ends. A slow one
// doesn't send all of its body, so the server waits for it. sent gets a value after each
// request that's out.
func flood(ctx context.Context, address string, slow bool, sent chan<- struct{}) {
	request := "POST /webhooks/github HTTP/1.1\r\nHost: a\r\nContent-Length: 9\r\n"
	if slow {
		request += "X-Hub-Signature-256: sha256=00\r\n\r\n{"
	} else {
		request += "\r\n"
	}

	var dialer net.Dialer

	dialer.Timeout = time.Second

	for ctx.Err() == nil {
		conn, err := dialer.DialContext(ctx, "tcp", address)
		if err == nil {
			sendAndWait(conn, request, sent)
		}

		select {
		case <-ctx.Done():
		case <-time.After(10 * time.Millisecond):
		}
	}
}

// sendAndWait writes request, and closes conn once the server has, or after 5 seconds.
func sendAndWait(conn net.Conn, request string, sent chan<- struct{}) {
	defer func() { _ = conn.Close() }()

	_, err := io.WriteString(conn, request)
	if err != nil || conn.SetReadDeadline(time.Now().Add(5*time.Second)) != nil {
		return
	}

	select {
	case sent <- struct{}{}:
	default:
	}

	_, _ = io.Copy(io.Discard, conn)
}

// Liveness: after SIGHUP, the server ends although requests without a valid signature keep
// arriving at the webhook's address, some of them slow.
//
//nolint:paralleltest // The signal reaches the server of each test in this process.
func TestSIGHUPDuringWebhookFlood(t *testing.T) {
	// This also keeps a signal after the server's end from ending the test.
	hangups := make(chan os.Signal, 1)
	signal.Notify(hangups, syscall.SIGHUP)
	t.Cleanup(func() { signal.Stop(hangups) })

	cfg := listenerConfig(localIP, "")
	cfg.Folders.Store = stateFolder(t)

	server := serve(t, cfg, slog.Default().Handler())

	ctx, leave := context.WithCancel(t.Context())

	var clients sync.WaitGroup

	defer clients.Wait()
	defer leave()

	sent := make(chan struct{}, 1)
	// A slow request takes 3 seconds, so one of these four is in flight at each moment.
	for index := range 8 {
		clients.Go(func() { flood(ctx, server.webhooks, index%2 == 0, sent) })

		select {
		case <-sent:
		case <-time.After(10 * time.Second):
			t.Fatal("no request is out")
		}

		<-time.After(375 * time.Millisecond)
	}

	self, err := os.FindProcess(os.Getpid())
	requireOK(t, err)
	requireOK(t, self.Signal(syscall.SIGHUP))

	select {
	case err = <-server.done:
		requireOK(t, err)
	case <-time.After(15 * time.Second):
		t.Error("the server goes on")
		server.stop(t)
	}
}
