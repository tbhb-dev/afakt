// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package server

import (
	"bufio"
	"bytes"
	"context"
	"database/sql"
	"encoding/base64"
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
	"regexp"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"go.temporal.io/sdk/client"

	sdkworker "go.temporal.io/sdk/worker"

	"go.tbhb.dev/afakt/internal/adapter/outbound/imagecache"
	"go.tbhb.dev/afakt/internal/adapter/outbound/secretstore/secretstoretest"
	"go.tbhb.dev/afakt/internal/adapter/outbound/serverfiles"
	"go.tbhb.dev/afakt/internal/adapter/outbound/store/postgres"
	"go.tbhb.dev/afakt/internal/adapter/outbound/store/sqlite"
	"go.tbhb.dev/afakt/internal/adapter/outbound/store/storetest"
	"go.tbhb.dev/afakt/internal/adapter/outbound/temporalserver"
	"go.tbhb.dev/afakt/internal/adapter/outbound/vmimage"
	"go.tbhb.dev/afakt/internal/adapter/outbound/vmimage/vmimagetest"
	"go.tbhb.dev/afakt/internal/app/secrets"
	"go.tbhb.dev/afakt/internal/app/workers"
	"go.tbhb.dev/afakt/internal/config"
	"go.tbhb.dev/afakt/internal/domain/agent"
	"go.tbhb.dev/afakt/internal/domain/llmprofile"
	"go.tbhb.dev/afakt/internal/domain/secret"
	"go.tbhb.dev/afakt/internal/domain/worker"
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/support/faults"
	"go.tbhb.dev/afakt/internal/support/idbytes"
)

const unixNetwork = "unix"

// Capture the actual ephemeral ports without reserving and releasing a port.
type listenerLog struct {
	slog.Handler

	addresses chan string
}

func (l listenerLog) Handle(ctx context.Context, record slog.Record) error {
	// First, because a test that has the addresses can read the log.
	err := l.Handler.Handle(ctx, record)

	if record.Message == "listening" {
		record.Attrs(func(attr slog.Attr) bool {
			if attr.Key == "address" {
				l.addresses <- attr.Value.String()
			}

			return true
		})
	}

	return err //nolint:wrapcheck // slog ignores it, and no test looks at it.
}

func (l listenerLog) WithAttrs(attrs []slog.Attr) slog.Handler {
	return listenerLog{l.Handler.WithAttrs(attrs), l.addresses}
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
		PostgresPasswordFile: "", NATSCredsFile: "", WebhookSecretFile: "",
		Version: "test",

		Port: 0, Source: "test", WorkerName: "", Worker: unset.Worker,
		Server: config.Server{
			API: host, Socket: socket,
			UnauthenticatedBinds: []string{"loopback", "unix", "100.64.0.0/10"},
			WebOrigin:            "", WebAddresses: nil, WebPort: 0,
		},
	}
}

func TestRunRefusesWildcard(t *testing.T) {
	t.Parallel()

	addresses := make(chan string, 1)
	log := slog.New(listenerLog{slog.Default().Handler(), addresses})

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
	checkStreamFault(t, state, "event-stream-unavailable")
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
func checkStreamFault(t *testing.T, state, fault string) string {
	t.Helper()

	var logs bytes.Buffer

	addresses := make(chan string, 1)
	log := slog.New(listenerLog{slog.NewTextHandler(&logs, nil), addresses})
	cfg := listenerConfig("127.0.0.1", "")
	cfg.Folders.Store = state

	ctx, stop := context.WithCancel(t.Context())
	defer stop()

	done := make(chan error, 1)

	go func() { done <- Run("")(ctx, log, cfg) }()

	select {
	case address := <-addresses:
		status, _ := caller(t, "tcp", address)("GET /healthz", "")
		if status != http.StatusOK {
			t.Error("healthz:", status)
		}
	case err := <-done:
		t.Fatal("the server didn't start:", err)
	case <-time.After(time.Minute):
		t.Fatal("no listener")
	}

	stop()
	requireOK(t, <-done)

	if !strings.Contains(logs.String(), "fault="+fault) ||
		strings.Count(logs.String(), "fault=event-stream-unavailable")+
			strings.Count(logs.String(), "fault=content-store-unavailable") != 1 {
		t.Error("expected one report of", fault, logs.String())
	}

	return logs.String()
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
	log := slog.New(listenerLog{handler, addresses})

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

// A hosted server has PostgreSQL and no data folder. Start it before the
// servers that use the same database through PgBouncer.
func checkHostedServer(t *testing.T, direct string) {
	t.Helper()

	ctx := restartContext(t)
	cfg := listenerConfig("127.0.0.1", "")
	cfg.PostgresURL = direct

	var entry secret.AuditEntry

	entry.Event, entry.SecretID = secret.Created, secret.NewID(time.Now(), idbytes.New())
	entry.Version, entry.Actor = 1, "tester"

	for start := range 2 {
		var folder string

		withServer(ctx, t, cfg, func(conn client.Client) {
			folder = temporaryNATS(t)
			store, err := postgres.Open(ctx, direct)
			requireOK(t, err)

			if start == 0 {
				requireOK(t, errors.Join(store.AppendSecretAudit(ctx, entry), store.Close()))
				startWaiting(ctx, t, conn)

				return
			}

			found, err := store.HasSecretCreation(ctx, entry.SecretID)
			requireOK(t, errors.Join(err, store.Close()))

			if !found {
				t.Error("audit entry missing after restart")
			}

			// The adapter distinguishes a missing workflow from an unavailable server.
			read, cancel := context.WithTimeout(ctx, 5*time.Second)
			defer cancel()

			_, err = (temporalserver.AgentStarter{Client: conn}).Result(read, waitingLaunch)
			if !errors.Is(err, agent.ErrLaunchNotFound) {
				t.Errorf("workflow after restart: %v, want not found", err)
			}
		})

		_, err := os.Stat(folder)
		if !os.IsNotExist(err) {
			t.Errorf("NATS left %s after stop: %v", folder, err)
		}
	}
}

func temporaryNATS(t *testing.T) string {
	t.Helper()

	folders, err := filepath.Glob(filepath.Join(os.TempDir(), "afakt-nats-*"))
	if err != nil || len(folders) != 1 {
		t.Fatalf("temporary NATS folders: %v, %v", folders, err)

		return ""
	}

	return folders[0]
}

type reportSave func(context.Context, worker.Report) error

func (save reportSave) SaveWorkerReport(ctx context.Context, report worker.Report) error {
	return save(ctx, report)
}

// The server doesn't end while it still saves a worker's report, however long the database
// takes. What cancels the save is the link's, and the store's.
func TestStopDuringReport(t *testing.T) {
	t.Parallel()

	cfg := listenerConfig("127.0.0.1", "")
	cfg.Folders.Store = stateFolder(t)
	cfg.Folders.Link = filepath.Join(cfg.Folders.Store, "link.sock")
	files := serverfiles.New(nil)
	api, err := newAPI(cfg, files)
	requireOK(t, err)

	saving, resume := make(chan struct{}), make(chan struct{})
	reports := workers.New(reportSave(func(context.Context, worker.Report) error {
		close(saving)

		<-resume

		return nil
	}))
	addresses, done := make(chan string, 1), make(chan error, 1)
	log := slog.New(listenerLog{slog.Default().Handler(), addresses})
	ctx, stop := context.WithCancel(t.Context())

	defer stop()

	go func() {
		creator := secrets.NewCreator(nil, nil, nil, nil)
		done <- runServer(ctx, log, cfg, secret.Bytes{}, creator, nil, files, api, reports)
	}()

	select {
	case <-addresses:
	case err := <-done:
		t.Fatal(err)
	}

	answered := postReport(t, cfg.Folders.Link)

	<-saving
	stop()

	select {
	case err := <-done:
		t.Fatalf("the server left a save behind: %v", err)
	case <-time.After(saveMargin):
		close(resume)
	}

	requireOK(t, <-done)
	<-answered
}

// A stop can close the real connection before there's an answer.
func postReport(t *testing.T, link string) <-chan struct{} {
	t.Helper()

	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost,
		"http://localhost/v1/worker-reports", strings.NewReader(reportBody))
	requireOK(t, err)
	client := clientTransport(t, unixNetwork, link)
	done := make(chan struct{})

	go func() {
		defer close(done)

		resp, err := client.RoundTrip(req)
		if err == nil {
			_ = resp.Body.Close()
		}
	}()

	return done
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

	launch := `{"worker":"beta","harness":"claude","llm_profile":"claude-code:try",` +
		`"image_digest":"sha256:` + strings.Repeat("a", 64) + `","prompt":"- Reply with READY"}`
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

// Safety: against the built-in Temporal, only a poll of the worker's own poller
// after the mark clears NotPolling: not no poll or an older one. While Temporal
// is away, nothing gets marked or cleared.
func TestNotPollingAgainstTemporal(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()

	marks := newMarks(ctx, t)
	requireOK(t, storetest.InsertReserved(ctx, marks.database, "1", markedWorker))

	first, again := marks.look(ctx, t), marks.look(ctx, t)
	if !first || !again {
		t.Fatal("a worker without a poller isn't marked")
	}

	stopPolling := marks.poll(ctx, t)

	for marks.look(ctx, t) && ctx.Err() == nil {
		time.Sleep(100 * time.Millisecond)
	}

	stopPolling()
	requireOK(t, storetest.InsertReserved(ctx, marks.database, "2", markedWorker))

	if !marks.look(ctx, t) {
		t.Error("an older poll cleared the mark")
	}

	marks.stop()
	requireOK(t, storetest.InsertReserved(ctx, marks.database, "3", markedWorker))

	var state string

	marked := marks.look(ctx, t)
	requireOK(t, marks.database.QueryRowContext(ctx,
		"SELECT state FROM workload_starts WHERE request_key='3'").Scan(&state))

	if !marked || state != "reserved" {
		t.Errorf("without Temporal: marked %t, %s", marked, state)
	}
}

const markedWorker = "worker_01kc000000e008000000000001"

// marks is a server's watcher with a built-in Temporal and one worker.
type marks struct {
	database *sql.DB
	temporal temporalserver.Running
	watcher  *workers.Watcher
	read     func(context.Context, string) (worker.Record, error)
	stop     func()
}

func newMarks(ctx context.Context, t *testing.T) marks {
	t.Helper()

	quiet := slog.New(slog.DiscardHandler)
	store, path, err := sqlite.Folder{State: t.TempDir(), Log: quiet}.Open(ctx)
	requireOK(t, err)
	t.Cleanup(func() { requireOK(t, store.Close()) })

	temporal, err := temporalserver.Open(ctx, "", "", "dev", "", quiet)
	requireOK(t, err)

	stop := sync.OnceFunc(temporal.Stop)
	t.Cleanup(stop)

	requireOK(t, storetest.Register(ctx, store, markedWorker))

	watcher := workers.NewWatcher(store, temporal, time.Now().Add(-time.Hour))

	return marks{storetest.OpenSQL(t, "sqlite", path), temporal, watcher, store.ReadWorker, stop}
}

// look runs the watcher once, and says whether the worker is marked then.
func (m marks) look(ctx context.Context, t *testing.T) bool {
	t.Helper()

	requireOK(t, m.watcher.Look(ctx, time.Now()))

	record, err := m.read(ctx, markedWorker)
	requireOK(t, err)

	return !record.NotPollingSince.IsZero()
}

// poll starts the worker's poller, and returns what stops it.
func (m marks) poll(ctx context.Context, t *testing.T) func() {
	t.Helper()

	var opts client.Options

	opts.HostPort, opts.Namespace = m.temporal.Address(), m.temporal.Namespace()

	conn, err := client.DialContext(ctx, opts)
	if err != nil || conn == nil {
		panic(err) // The analyzer needs a terminating path.
	}

	t.Cleanup(conn.Close)

	var options sdkworker.Options

	options.Identity = markedWorker
	poller := sdkworker.New(conn, worker.PollQueue(markedWorker), options)
	poller.RegisterActivity(func(context.Context) error { return nil })
	requireOK(t, poller.Start())

	return poller.Stop
}
