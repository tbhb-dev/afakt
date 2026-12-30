// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package server

import (
	"bufio"
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/nats-io/nats.go/jetstream"
	"go.temporal.io/sdk/client"

	natsserver "github.com/nats-io/nats-server/v2/server"
	natsgo "github.com/nats-io/nats.go"

	eventsv1 "go.tbhb.dev/afakt/api/events/v1"
	"go.tbhb.dev/afakt/internal/adapter/outbound/imagecache"
	"go.tbhb.dev/afakt/internal/adapter/outbound/secretstore/secretstoretest"
	"go.tbhb.dev/afakt/internal/adapter/outbound/store/sqlite"
	"go.tbhb.dev/afakt/internal/adapter/outbound/store/storetest"
	"go.tbhb.dev/afakt/internal/adapter/outbound/temporalserver"
	"go.tbhb.dev/afakt/internal/adapter/outbound/vmimage"
	"go.tbhb.dev/afakt/internal/adapter/outbound/vmimage/vmimagetest"
	"go.tbhb.dev/afakt/internal/app/secrets"
	"go.tbhb.dev/afakt/internal/config"
	"go.tbhb.dev/afakt/internal/domain/llmprofile"
	"go.tbhb.dev/afakt/internal/domain/secret"
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/support/faults"
	"go.tbhb.dev/afakt/internal/support/wirecheck"
)

const unixNetwork, apiListens = "unix", "listening" // apiListens is a log message.

// Capture the actual ephemeral ports without reserving and releasing a port.
type listenerLog struct {
	slog.Handler

	addresses chan string
	message   string // Of the listeners whose addresses it passes on.
}

func (l listenerLog) Handle(ctx context.Context, record slog.Record) error {
	// First, because a test that has the addresses can read the log.
	err := l.Handler.Handle(ctx, record)

	if record.Message == l.message {
		record.Attrs(func(attr slog.Attr) bool {
			if attr.Key == "address" {
				l.addresses <- attr.Value.String()
			}

			return true
		})
	}

	if err != nil {
		return fmt.Errorf("log: %w", err)
	}

	return nil
}

func (l listenerLog) WithAttrs(attrs []slog.Attr) slog.Handler {
	return listenerLog{l.Handler.WithAttrs(attrs), l.addresses, l.message}
}

func requireOK(t *testing.T, err error) {
	t.Helper()

	if err != nil {
		t.Fatal(err)
	}
}

// socketFolder returns a private folder whose path is short enough for a socket.
func socketFolder(t *testing.T) string {
	t.Helper()

	//nolint:usetesting // Bazel's own folder is too long for a socket.
	folder, err := os.MkdirTemp("/tmp", "afakt")
	requireOK(t, err)
	t.Cleanup(func() { requireOK(t, os.RemoveAll(folder)) })

	return folder
}

// askForDump asks this process for a stack dump, on a system that has the signal. If the
// server doesn't catch it, the test's process ends.
func askForDump(t *testing.T) {
	t.Helper()

	self, err := os.FindProcess(os.Getpid())
	requireOK(t, err)

	if self.Signal(syscall.Signal(0)) == nil {
		requireOK(t, self.Signal(syscall.SIGQUIT))
	}
}

const temporalAddress, temporalNamespace = "AFAKT_TEMPORAL_ADDRESS", "AFAKT_TEMPORAL_NAMESPACE"

// TestMain starts one Temporal for all servers. SQLite keeps the database of a stopped one
// in memory, and one for each took over a gigabyte.
func TestMain(m *testing.M) {
	temporal, err := temporalserver.Start(
		context.Background(), "test", "", slog.New(slog.DiscardHandler),
	)
	if err != nil || temporal == nil {
		panic(err)
	}

	err = errors.Join(os.Setenv(temporalAddress, temporal.GetFrontendHostPort()),
		os.Setenv(temporalNamespace, temporal.GetDefaultNamespace()))
	if err != nil {
		panic(err)
	}

	os.Exit(m.Run())
}

func listenerConfig(host, socket string) config.Config {
	var unset config.Config

	addresses := unset.Addresses
	addresses.TemporalAddress = os.Getenv(temporalAddress)
	addresses.TemporalNamespace = os.Getenv(temporalNamespace)

	return config.Config{
		Addresses:            addresses,
		Folders:              unset.Folders,
		PostgresPasswordFile: "", NATSCredsFile: "",
		Version: "test",

		Port: 0, Source: "test", WorkerName: "", Worker: unset.Worker,
		Server: config.Server{
			API: host, Socket: socket,
			UnauthenticatedBinds: []string{"loopback", "unix", "100.64.0.0/10"},
			WebOrigin:            "", WebAddresses: nil, WebPort: 0,
			WebhookAddress: "", WebhookPort: 0,
		},
	}
}

func TestRunRefusesWildcard(t *testing.T) {
	t.Parallel()

	addresses := make(chan string, 1)
	log := slog.New(listenerLog{slog.Default().Handler(), addresses, apiListens})

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	err := Run("")(ctx, log, listenerConfig("0.0.0.0", ""))
	if !errors.Is(err, config.ErrBind) {
		t.Errorf("Run: %v, want ErrBind", err)
	}

	select {
	case address := <-addresses:
		t.Errorf("refused listener started on %s", address)
	default:
	}
}

// A stop while the database opens ends the server without an error. The same database
// fails a server that nobody stops.
func TestStopWhileDatabaseOpens(t *testing.T) {
	t.Parallel()

	cfg := listenerConfig("127.0.0.1", "")
	cfg.Folders.Store = t.TempDir()

	// A folder in the database's place can't open.
	requireOK(t, os.Mkdir(filepath.Join(cfg.Folders.Store, "server.db"), 0o700))
	requireOK(t, tryStart(t, cfg)) // With this database, it stops the server at once.

	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()

	err := Run("")(ctx, slog.New(slog.DiscardHandler), cfg)
	if err == nil || ctx.Err() != nil {
		t.Errorf("a database that can't open: %v", err)
	}
}

// NATS can't use a folder that's a file, so it can't keep the stream.
func TestServerStartsWithoutStream(t *testing.T) {
	t.Parallel()

	state := stateFolder(t)
	requireOK(t, os.WriteFile(filepath.Join(state, "nats"), nil, 0o600))

	logs := checkStreamFault(t, state, "event-stream-unavailable", func(address string) {
		status := deliver(t, address, "no-stream", pullRequest, sign(webhookKey, pullRequest))
		if status != http.StatusServiceUnavailable {
			t.Error("a signed webhook without a stream gets", status)
		}
	})
	if !strings.Contains(logs, "no response from stream") {
		t.Error("the log doesn't say why a webhook failed:", logs)
	}
}

func TestServerStartsWithoutContent(t *testing.T) {
	t.Parallel()

	state := stateFolder(t)
	serverStorage(t.Context(), t, state, "seal")

	logs := checkStreamFault(t, state, "content-store-unavailable")
	for _, want := range []string{"check the AFAKT_CONTENT bucket", "AFAKT_CONTENT is sealed"} {
		if !strings.Contains(logs, want) {
			t.Error("the log doesn't say", want, logs)
		}
	}
}

// checkStreamFault starts the server, expects one report of fault, and returns its log.
func checkStreamFault(t *testing.T, state, fault string, use ...func(webhooks string)) string {
	t.Helper()

	var logs bytes.Buffer

	cfg := listenerConfig("127.0.0.1", "")
	cfg.Folders.Store = state
	address, webhooks, send, stop := serve(t, cfg, slog.NewTextHandler(&logs, nil),
		secretstoretest.NewFake(0))
	createWebhookSecret(t, send, "hooks", webhookKey)

	status, _ := caller(t, "tcp", address)("GET /healthz", "")
	if status != http.StatusOK {
		t.Error("healthz:", status)
	}

	for _, do := range use {
		do(webhooks)
	}

	stop()

	if !strings.Contains(logs.String(), "fault="+fault) ||
		strings.Count(logs.String(), "fault=event-stream-unavailable")+
			strings.Count(logs.String(), "fault=content-store-unavailable") != 1 {
		t.Error("expected one report of", fault, logs.String())
	}

	return logs.String()
}

const pullRequestCommit = "6dcb09b5b57875f334f61aebed695e2e4193db5e"

// webhookKey signs the webhooks of these tests. It's as short as a secret can be.
const webhookKey = "made-up-webhook-key-of-the-tests"

// marked is in each text of pullRequest that a stranger can write.
const marked = "text-of-a-stranger-7c1f"

const pullRequest = `{"action":"opened","number":42,"repository":{"id":1296269},` +
	`"installation":{"id":12345678},"sender":{"login":"` + marked + `"},"pull_request":{` +
	`"title":"` + marked + `","body":"` + marked + `","user":{"login":"` + marked + `"},` +
	`"head":{"ref":"` + marked + `","sha":"` + pullRequestCommit + `"},` +
	`"updated_at":"2026-01-15T09:30:00Z"}}`

// serve starts the server with the webhook's listener. It returns the address of the API,
// that of the webhook route, what sends a request to the socket, and what stops the server.
func serve(
	t *testing.T, cfg config.Config, handler slog.Handler, values secrets.ValueStore,
) (string, string, func(target, body string) (int, string), func()) {
	t.Helper()

	cfg.Server.WebhookAddress = "127.0.0.1"
	cfg.Server.Socket = filepath.Join(socketFolder(t), "s")

	addresses, done := make(chan string, 2), make(chan error, 1)
	webhooks := make(chan string, 1)
	ctx, stop := context.WithCancel(t.Context())
	t.Cleanup(stop)

	log := slog.New(listenerLog{
		listenerLog{handler, webhooks, "listening for webhooks"}, addresses, apiListens,
	})

	var noImages secrets.Pull

	go func() {
		done <- run(ctx, log, cfg, values, secretProviders(""), noProvider(), noImages)
	}()

	var address string

	for range 2 {
		select {
		case listening := <-addresses:
			if listening != cfg.Server.Socket {
				address = listening
			}
		case err := <-done:
			t.Fatal("the server didn't start:", err)
		case <-time.After(time.Minute):
			t.Fatal("no listener")
		}
	}

	return address, <-webhooks, caller(t, unixNetwork, cfg.Server.Socket), func() {
		stop()
		requireOK(t, <-done)
	}
}

// webhookSecret is the request that stores value as the webhook's secret.
func webhookSecret(name, value string) string {
	return `{"name":"` + name + `","type":"github-webhook-secret","data":{"secret":` +
		strconv.Quote(value) + `}}`
}

// createWebhookSecret stores value, and returns the record.
func createWebhookSecret(
	t *testing.T, send func(target, body string) (int, string), name, value string,
) string {
	t.Helper()

	status, record := send(createRoute, webhookSecret(name, value))
	if status != http.StatusCreated {
		t.Fatal("create:", status, record)
	}

	return record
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

	opts.Host, opts.Port, opts.NoSigs = "127.0.0.1", natsserver.RANDOM_PORT, true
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

	cfg := listenerConfig("127.0.0.1", "")
	cfg.Folders.Store = stateFolder(t)

	var stream func() jetstream.Stream

	cfg.NATSURL, stream = startBroker(t)

	_, address, send, stop := serve(t, cfg, slog.Default().Handler(), secretstoretest.NewFake(0))
	defer stop()

	createWebhookSecret(t, send, "hooks", webhookKey)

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
		`{"kind":"pull","id":"42","repositoryID":"1296269",`+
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

// Run adds the Temporal coordinates to the log before it starts the listeners.
type temporalLog struct {
	slog.Handler

	opts *client.Options
}

func (l temporalLog) WithAttrs(attrs []slog.Attr) slog.Handler {
	for _, attr := range attrs {
		switch attr.Key {
		case "temporal":
			l.opts.HostPort = attr.Value.String()
		case "namespace":
			l.opts.Namespace = attr.Value.String()
		}
	}

	return temporalLog{l.Handler.WithAttrs(attrs), l.opts}
}

// Each Run needs its own Temporal, even though TestMain started one for the other tests.
// Only a new connection to the real listener can show which history the server opened.
func withServer(ctx context.Context, t *testing.T, cfg config.Config, use func(client.Client)) {
	t.Helper()

	cfg.TemporalAddress, cfg.TemporalNamespace = "", ""
	addresses, done := make(chan string, 2), make(chan error, 1) // TCP, and a socket.

	var opts client.Options

	handler := temporalLog{slog.NewTextHandler(t.Output(), nil), &opts}
	log := slog.New(listenerLog{handler, addresses, apiListens})

	run, stop := context.WithCancel(ctx)
	defer stop()

	go func() { done <- Run("")(run, log, cfg) }()

	select {
	case <-addresses:
	case err := <-done:
		t.Fatalf("server stopped before listening: %v", err)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}

	defer func() {
		stop()

		select {
		case err := <-done:
			requireOK(t, err)
		case <-ctx.Done():
			t.Fatal("waiting for the server to stop:", ctx.Err())
		}
	}()

	if opts.HostPort == "" || opts.Namespace == "" {
		t.Fatal("the server did not report its Temporal address and namespace")
	}

	conn, err := client.DialContext(ctx, opts)
	if err != nil {
		t.Fatal(err)

		return
	}

	defer conn.Close()

	use(conn)
}

// Bazel supplies the NATS test program. Only that package has the connection to
// the broker, which has no listener. Open its files only between runs of afakt.
func serverStorage(ctx context.Context, t *testing.T, state, action string) {
	t.Helper()

	cmd := exec.CommandContext(ctx, "internal/adapter/outbound/nats/nats_test_/nats_test",
		"-test.run=^TestStreamSurvivesRestart$", "-test.v", "-test.timeout=20s")

	cmd.Env = append(os.Environ(), "AFAKT_TEST_STREAM="+filepath.Join(state, "nats"),
		"AFAKT_TEST_ACTION="+action)

	output, err := cmd.CombinedOutput()
	if err != nil || !bytes.Contains(output, []byte(action+" NATS data")) {
		t.Errorf("%s NATS data: %v\n%s", action, err, output)
	}
}

func restartContext(t *testing.T) context.Context {
	t.Helper()

	home := t.TempDir()
	for _, key := range []string{"USERPROFILE", "TMPDIR", "TEMP", "TMP"} {
		t.Setenv(key, home)
	}

	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	t.Cleanup(cancel)

	return ctx
}

// A clean restart with the same folder keeps the profile, waiting workflow, external event
// and workload input, and the API reads workloads from that database. This covers the stop in
// records-after-restart.
func TestServerRestart(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	ctx := restartContext(t)
	cfg := listenerConfig("127.0.0.1", filepath.Join(socketFolder(t), "s"))
	cfg.Folders.Store = stateFolder(t)

	var runID, profileID string

	withServer(ctx, t, cfg, func(conn client.Client) {
		profileID = saveProfile(ctx, t, cfg.Folders.Store, secretstoretest.NewFake(0))
		runID = startWaiting(ctx, t, conn)
	})
	serverStorage(ctx, t, cfg.Folders.Store, "publish")

	withServer(ctx, t, cfg, func(conn client.Client) {
		store, _, err := sqlite.Folder{State: cfg.Folders.Store, Log: nil}.Open(ctx)
		requireOK(t, err)

		var key llmprofile.Lookup

		key.ID = profileID
		_, err = store.ReadLLMProfile(ctx, defaultProject, key)
		requireOK(t, errors.Join(err, store.Close()))

		_, err = conn.DescribeWorkflowExecution(ctx, waitingID, runID)
		if err != nil {
			t.Error("workflow after restart:", err)
		}

		checkNoWorkload(ctx, t, cfg.Server.Socket)
	})
	serverStorage(ctx, t, cfg.Folders.Store, "read")
}

// checkNoWorkload asks the server's API for a workload that its database doesn't have.
func checkNoWorkload(ctx context.Context, t *testing.T, socket string) {
	t.Helper()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		"http://localhost/api/v1/workloads/workload_01kc000000e008000000000009", nil)
	requireOK(t, err)

	resp, err := clientTransport(t, unixNetwork, socket).RoundTrip(req)
	if err != nil {
		t.Fatal(err)

		return
	}

	defer func() { _ = resp.Body.Close() }()

	answer, err := io.ReadAll(resp.Body)
	requireOK(t, err)

	if resp.StatusCode != http.StatusNotFound || !strings.Contains(string(answer), `"not-found"`) {
		t.Errorf("a workload that the database doesn't have: %d %s", resp.StatusCode, answer)
	}
}

const (
	waitingLaunch = "restart"
	waitingID     = "agent-launch/" + waitingLaunch
)

// No worker polls this queue. Temporal confirms the start before ExecuteWorkflow returns.
func startWaiting(ctx context.Context, t *testing.T, conn client.Client) string {
	t.Helper()

	var opts client.StartWorkflowOptions

	opts.ID, opts.TaskQueue = waitingID, "restart"

	run, err := conn.ExecuteWorkflow(ctx, opts, "Wait")
	if err != nil {
		t.Fatal(err)

		return ""
	}

	return run.GetRunID()
}

// The server's pull of the private image checks the signature with Sigstore, says so when that
// check can't start, and reports a registry that fails to its log. Only the registry is a
// stand-in. No part of a refused image arrives, and nothing shows the token.
func TestImagePull(t *testing.T) {
	t.Parallel()

	site := vmimagetest.PrivateSite(t, runtime.GOARCH)

	var outage sync.Once

	site.Fail = func(*http.Request) int {
		status := 0

		outage.Do(func() { status = http.StatusBadGateway })

		return status
	}

	var (
		logs    bytes.Buffer
		fetcher vmimage.Fetcher
	)

	fetcher.Transport = site
	pull := privateImage(slog.New(slog.NewTextHandler(&logs, nil)), fetcher)
	cache, token := t.TempDir(), secret.NewBytes([]byte(vmimagetest.PrivateToken))

	_, unsigned := pull.Images.Fetch(t.Context(), token, cache, "latest")
	parts, err := filepath.Glob(filepath.Join(cache, "[bp]*", "*")) // blobs, partial
	requireOK(t, err)

	// A signature to check, and a file where Sigstore's trusted root belongs.
	site.Registry.Sign(t, site.Registry.Tagged(vmimagetest.PrivateRepo, "latest"), []byte("x"))
	requireOK(t, os.WriteFile(filepath.Join(cache, "sigstore"), nil, 0o600))

	_, unchecked := pull.Images.Fetch(t.Context(), token, cache, "latest")

	const noRoot = "image-pull-failed: Sigstore's trusted root can't be loaded"

	_, cached := pull.Cache.(imagecache.Cache)
	// The pull drops an image's parts only for this error.
	if !errors.Is(unsigned, workload.ErrImageUnsigned) ||
		fmt.Sprint(unsigned) != "image-not-signed" || fmt.Sprint(unchecked) != noRoot ||
		len(parts) != 0 || !cached || pull.Unsupported != nil {
		t.Errorf("unsigned %v, unchecked %v, parts %v, %+v", unsigned, unchecked, parts, pull)
	}

	said := fmt.Sprint(unsigned, unchecked) + logs.String()
	if !strings.Contains(said, "fault="+faults.ImageRegistryUnreachable.String()) {
		t.Errorf("the log lacks the registry's fault: %s", &logs)
	}

	for _, needle := range []string{
		vmimagetest.PrivateToken,
		base64.StdEncoding.EncodeToString([]byte(vmimagetest.PrivateToken)),
		base64.StdEncoding.EncodeToString([]byte(site.SignIn)), "signature=", "session",
	} {
		if strings.Contains(said, needle) {
			t.Errorf("%q is in %s", needle, said)
		}
	}
}

const routeValue = "made-up-value-5e02"

func clientTransport(t *testing.T, network, address string) *http.Transport {
	t.Helper()

	var (
		dialer    net.Dialer
		transport http.Transport
	)

	if strings.HasSuffix(address, "/link.sock") {
		transport.Protocols = new(http.Protocols)
		transport.Protocols.SetUnencryptedHTTP2(true)
	}

	transport.DialContext = func(ctx context.Context, _, _ string) (net.Conn, error) {
		return dialer.DialContext(ctx, network, address)
	}
	t.Cleanup(transport.CloseIdleConnections)

	return &transport
}

// caller sends a body to a method and a path over one network and address, and returns
// the status and the answer.
func caller(t *testing.T, network, address string) func(target, sent string) (int, string) {
	t.Helper()

	transport := clientTransport(t, network, address)

	return func(target, sent string) (int, string) {
		t.Helper()

		method, path, _ := strings.Cut(target, " ")
		req, err := http.NewRequestWithContext(
			t.Context(), method, "http://localhost"+path, strings.NewReader(sent),
		)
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

// The launch that the route accepts is in Temporal's history, without the provider's
// credential, and its execution timeout cuts no limit of AgentLauncher.
func TestLaunchHistory(t *testing.T) {
	t.Parallel()

	var logs bytes.Buffer

	state, values := stateFolder(t), secretstoretest.NewFake(0)
	createProfile(t, state, values)
	send, stop := startSignIns(t, &logs, state, values, nil, noProvider())

	launch := `{"worker":"beta","harness":"claude","llmProfile":"claude-code:try",` +
		`"imageDigest":"sha256:` + strings.Repeat("a", 64) + `","prompt":"- Reply with READY"}`
	status, body := send("POST /api/v1/agent-launch-requests", launch)

	requireOK(t, stop())

	// The server has stopped, but Temporal still holds its history.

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
		start.GetWorkflowType().GetName() != "AgentLauncher" || start.GetRetryPolicy() != nil {
		t.Fatal("Temporal recorded different start options")
	}

	if strings.Contains(event.String()+logs.String(), routeValue) {
		t.Error("the provider credential left the gateway")
	}
}

const workersRoute = "GET /api/v1/workers"

// startListening runs a server with this version until the function that it returns
// stops it. It returns once the server listens.
func startListening(t *testing.T, cfg config.Config, version string) func() {
	t.Helper()

	cfg.Version = version
	ctx, stop := context.WithCancel(t.Context())
	reader, writer := io.Pipe()
	done := make(chan error, 1)

	go func() {
		done <- Run("")(ctx, slog.New(slog.NewTextHandler(writer, nil)), cfg)

		_ = writer.Close()
	}()

	var logged strings.Builder

	for lines := bufio.NewScanner(reader); !strings.Contains(logged.String(), "msg=listening"); {
		if !lines.Scan() {
			t.Fatalf("Run() = %v, log %s", <-done, &logged)
		}

		logged.WriteString(lines.Text() + "\n")
	}

	go func() { _, _ = io.Copy(io.Discard, reader) }()

	return func() {
		stop()
		requireOK(t, <-done)
	}
}

// readiness asks the server on socket for its one worker, and returns its condition.
func readiness(t *testing.T, socket string) string {
	t.Helper()

	status, body := caller(t, unixNetwork, socket)(workersRoute, "")

	// The composition root doesn't use the API's types.
	var list struct {
		Workers []struct {
			Status struct {
				Conditions []struct {
					Status string `json:"status"`
					Reason string `json:"reason"`
				} `json:"conditions"`
			} `json:"status"`
		} `json:"workers"`
	}

	requireOK(t, json.Unmarshal([]byte(body), &list))

	if status != 200 || len(list.Workers) != 1 {
		t.Fatalf("list: %d %s", status, body)

		return "" // for nilaway, which doesn't see that Fatal ends the test
	}

	ready := list.Workers[0].Status.Conditions[0]

	return strings.TrimSpace(ready.Status + " " + ready.Reason)
}

// Safety and liveness: after a restart, an update and a rollback of the server, each
// before the next report, a worker of another version isn't ready, and the worker's own
// reason comes back once the versions match again. It runs on both databases.
func TestWorkersAfterRestartAndUpdate(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	t.Run("sqlite", func(t *testing.T) {
		cfg := workerServer(t)
		path := filepath.Join(cfg.Folders.Store, "server.db")
		checkVersions(t, cfg, "sqlite", path)
	})

	// CI runs this binary with the database. Without it, only SQLite runs.
	if database := os.Getenv("AFAKT_TEST_SERVER_POSTGRES"); database != "" {
		t.Run("postgres", func(t *testing.T) {
			cfg := workerServer(t)
			cfg.PostgresURL = database
			checkVersions(t, cfg, "pgx", database)
		})
	}
}

// workerServer is the configuration of a server with the API's socket and link.sock.
func workerServer(t *testing.T) config.Config {
	t.Helper()

	folder := socketFolder(t)
	cfg := listenerConfig("127.0.0.1", filepath.Join(folder, "api.sock"))
	cfg.Folders.Store = stateFolder(t)
	cfg.Folders.Link = filepath.Join(folder, "link.sock")
	cfg.Folders.Runtime = folder

	return cfg
}

func checkVersions(t *testing.T, cfg config.Config, driver, path string) {
	t.Helper()

	const reason = "TakesNoLaunchesYet"

	report := strings.NewReplacer(`"version":"dev"`, `"version":"v1"`,
		`"status":"true","reason":""`, `"status":"false","reason":"`+reason+`"`).Replace(reportBody)

	stop := startListening(t, cfg, "v1")
	database := storetest.OpenSQL(t, driver, path)
	// Another test can have left a worker in the database that they share.
	empty := func() {
		_, err := database.ExecContext(context.WithoutCancel(t.Context()), "DELETE FROM workers")
		requireOK(t, err)
	}

	empty()
	t.Cleanup(empty)
	checkReport(t, cfg.Folders.Link, report, 200, "{}")

	if got := readiness(t, cfg.Server.Socket); got != "false "+reason {
		t.Errorf("after the report: %s", got)
	}

	for _, step := range []struct{ version, want string }{
		{"v1", "false " + reason},       // A restart.
		{"v2", "false VersionMismatch"}, // An update.
		{"v1", "false " + reason},       // A rollback.
	} {
		stop()

		stop = startListening(t, cfg, step.version)

		if got := readiness(t, cfg.Server.Socket); got != step.want {
			t.Errorf("a server with %s: %s, want %s", step.version, got, step.want)
		}
	}

	// No start and no read wrote to the row.
	const stored = `SELECT 1 FROM workers WHERE version='v1' AND revision=1 AND
		worker_not_ready_reason='` + reason + `' AND report_run=3 AND report_sequence=1`
	requireOK(t, database.QueryRowContext(t.Context(), stored).Scan(new(int)))

	stop()
}

const (
	reportRoute   = "POST /v1/worker-reports"
	removedAnswer = `{"removed":true}`
)

// Liveness: a removal through the API ends the worker's open report at once with
// removed, and every later report of that ID gets the same.
func TestRemovedWorkerReport(t *testing.T) {
	t.Parallel()

	cfg := workerServer(t)
	stop := startListening(t, cfg, "dev")
	t.Cleanup(stop)

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	report := caller(t, unixNetwork, cfg.Folders.Link)
	api := clientTransport(t, unixNetwork, cfg.Server.Socket)
	answered := make(chan string, 1)

	go func() {
		_, body := report(reportRoute, reportBody)
		answered <- strings.TrimSpace(body)
	}()

	const route = "/api/v1/workers/studio"

	// The first report has registered the worker once the API has it.
	tag := awaitTag(ctx, t, api, route)
	_, status := workerExchange(ctx, t, api, http.MethodDelete, route, tag, "")

	select {
	case body := <-answered:
		if status != http.StatusOK || body != removedAnswer {
			t.Errorf("removal %d, open report %s", status, body)
		}
	case <-time.After(5 * time.Second): // It's held for ten seconds without a removal.
		t.Fatal("the removal didn't end the open report")
	}

	checkLater(t, report)

	// Another worker takes the name, and a third one gets the hint.
	leaveOpen(t, cfg.Folders.Link, strings.Replace(reportBody, "000001", "000002", 1))

	awaitTag(ctx, t, api, route)
	checkTaken(t, report)
}

func checkLater(t *testing.T, report func(string, string) (int, string)) {
	t.Helper()

	later := strings.Replace(reportBody, `"sequence":1`, `"sequence":2`, 1)

	status, body := report(reportRoute, later)
	if status != 200 || strings.TrimSpace(body) != removedAnswer {
		t.Errorf("a later report: %d %s", status, body)
	}
}

func checkTaken(t *testing.T, report func(string, string) (int, string)) {
	t.Helper()

	third := strings.Replace(reportBody, "000001", "000003", 1)

	status, body := report(reportRoute, third)
	if status != 409 || !strings.Contains(body, "afakt worker remove NAME") {
		t.Errorf("a taken name: %d %s", status, body)
	}
}

// leaveOpen sends a report and drops its answer, which may come after the test.
func leaveOpen(t *testing.T, link, body string) {
	t.Helper()

	transport := clientTransport(t, unixNetwork, link)
	request, err := http.NewRequestWithContext(t.Context(), http.MethodPost,
		"http://localhost/v1/worker-reports", strings.NewReader(body))
	requireOK(t, err)

	go func() {
		response, err := transport.RoundTrip(request)
		if err == nil && response != nil {
			_ = response.Body.Close()
		}
	}()
}

// awaitTag reads the worker at path until there's one, and returns its ETag.
func awaitTag(ctx context.Context, t *testing.T, api http.RoundTripper, path string) string {
	t.Helper()

	var tag string
	for tag == "" && ctx.Err() == nil {
		tag, _ = workerExchange(ctx, t, api, http.MethodGet, path, "", "")
	}

	return tag
}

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

// hookServer is a server with the webhook's listener, and what sends to it.
type hookServer struct {
	hooks string
	send  func(target, body string) (int, string)
	stop  func()
}

func serveHooks(
	t *testing.T, cfg config.Config, handler slog.Handler, values secrets.ValueStore,
) hookServer {
	t.Helper()

	_, hooks, send, stop := serve(t, cfg, handler, values)

	return hookServer{hooks, send, stop}
}

// expect sends a webhook that key signed.
func (s hookServer) expect(t *testing.T, step, key string, want int) {
	t.Helper()

	got := deliver(t, s.hooks, "d", pullRequest, sign(key, pullRequest))
	if got != want {
		t.Error(step, got, "want", want)
	}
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
	newer := webhookKey + "-newer"

	checkFirstSecret(t, serveHooks(t, cfg, handler, values), newer)
	checkAfterRestart(t, serveHooks(t, cfg, handler, values), newer)
	checkLockedStart(t, cfg, values, newer)

	// Without the listener, nothing reads the secret.
	send, last := startSignIns(t, &logs, state, values, nil, noProvider())
	createWebhookSecret(t, send, "third", webhookKey+"-third")
	requireOK(t, last())

	// Three creates, and grants after two of them and at two starts.
	want := slices.Concat(slices.Repeat([]secret.Event{secret.Created}, 3),
		slices.Repeat([]secret.Event{secret.Granted}, 4))
	if got := auditEvents(t, state); !slices.Equal(got, want) {
		t.Error("audit entries:", got)
	}

	if strings.Contains(logs.String(), webhookKey[1:]) {
		t.Error("the log has a secret:", &logs)
	}
}

// checkRefusedSecrets expects no secret that's too short, or has space at an end.
func checkRefusedSecrets(t *testing.T, server hookServer) {
	t.Helper()

	short := webhookKey[1:]
	for _, value := range []string{short, short + "\n", webhookKey + "\n", " " + webhookKey} {
		status, answer := server.send(createRoute, webhookSecret("first", value))
		if status != http.StatusUnprocessableEntity || strings.Contains(answer, short) {
			t.Errorf("%q: %d %s", value, status, answer)
		}
	}
}

// checkFirstSecret gives a server without a secret one, and then a newer one.
func checkFirstSecret(t *testing.T, server hookServer, newer string) {
	t.Helper()

	server.expect(t, "without a secret", webhookKey, http.StatusUnauthorized)
	checkRefusedSecrets(t, server)

	var record struct{ ID string }

	created := createWebhookSecret(t, server.send, "first", webhookKey)
	requireOK(t, json.Unmarshal([]byte(created), &record))
	server.expect(t, "after the create", webhookKey, http.StatusAccepted)

	status, answer := server.send("POST /api/v1/llm-profiles",
		`{"provider":"anthropic-api","name":"hooks","secretID":"`+record.ID+`"}`)
	if status < http.StatusBadRequest {
		t.Error("an LLM profile took the secret:", status, answer)
	}

	createWebhookSecret(t, server.send, "second", newer)
	server.expect(t, "the older secret", webhookKey, http.StatusUnauthorized)
	server.expect(t, "the newer secret", newer, http.StatusAccepted)
	server.stop()
}

// checkAfterRestart waits for the read at start, which doesn't hold up the start, and
// then sends many requests that no secret signed.
func checkAfterRestart(t *testing.T, server hookServer, newer string) {
	t.Helper()

	signed := sign(newer, pullRequest)
	accepted := func() bool {
		return deliver(t, server.hooks, "d", pullRequest, signed) == http.StatusAccepted
	}

	for end := time.Now().Add(time.Minute); !accepted(); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("no secret after the restart")
		}
	}

	for range 50 {
		server.expect(t, "wrongly signed", "guess", http.StatusUnauthorized)

		got := deliver(t, server.hooks, "d", pullRequest, "")
		if got != http.StatusUnauthorized {
			t.Error("without a signature:", got)
		}
	}

	server.stop()
}

// signalLog says when the receiver has no secret.
type signalLog struct {
	slog.Handler

	seen chan struct{}
}

func (signalLog) Enabled(context.Context, slog.Level) bool { return true }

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
	log := signalLog{slog.DiscardHandler, seen}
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
