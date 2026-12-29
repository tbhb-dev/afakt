// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package server

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json/jsontext"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"testing"
	"time"

	"go.temporal.io/sdk/client"

	"go.tbhb.dev/afakt/internal/adapter/inbound/httpapi"
	"go.tbhb.dev/afakt/internal/adapter/outbound/secretstore/secretstoretest"
	"go.tbhb.dev/afakt/internal/adapter/outbound/serverfiles"
	"go.tbhb.dev/afakt/internal/adapter/outbound/store/postgres"
	"go.tbhb.dev/afakt/internal/adapter/outbound/store/records"
	"go.tbhb.dev/afakt/internal/adapter/outbound/store/sqlite"
	"go.tbhb.dev/afakt/internal/adapter/outbound/store/storetest"
	"go.tbhb.dev/afakt/internal/adapter/outbound/temporalserver"
	"go.tbhb.dev/afakt/internal/app/secrets"
	"go.tbhb.dev/afakt/internal/app/workers"
	"go.tbhb.dev/afakt/internal/config"
	"go.tbhb.dev/afakt/internal/domain/agent"
	"go.tbhb.dev/afakt/internal/domain/llmprofile"
	"go.tbhb.dev/afakt/internal/domain/secret"
	"go.tbhb.dev/afakt/internal/domain/worker"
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

		Port: 0, Source: "test", WorkerName: "",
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
	addresses, done := make(chan string, 1), make(chan error, 1)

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

// A clean restart with the same folder keeps the profile, waiting workflow,
// external event and workload input. This covers the stop in records-after-restart.
func TestServerRestart(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	ctx := restartContext(t)
	cfg := listenerConfig("127.0.0.1", "")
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
	})
	serverStorage(ctx, t, cfg.Folders.Store, "read")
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

func TestWorkloadAfterRestart(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	const (
		prefix  = "workload_01kc000000e00800000000000"
		project = "INSERT INTO projects (id, name) VALUES ($1, 'other')"
		other   = "project_01kc000000e008000000000002"
		get     = "GET /api/v1/workloads/" + prefix
		spec    = `{"type":"job","resources":{"vcpus":4,"memory":"8GiB"},"containers":[{
			"name":"main","command":["echo","hi"],
			"image":"example@sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"}]}`
	)

	var logs bytes.Buffer

	ctx, state, values := t.Context(), stateFolder(t), secretstoretest.NewFake(0)
	_, stop := startSignIns(t, &logs, state, values, nil, noProvider())
	database := storetest.OpenSQL(t, "sqlite", filepath.Join(state, "server.db"))
	_, err := database.ExecContext(ctx, project, other)
	requireOK(t, err)
	requireOK(t, storetest.InsertWorkload(ctx, database, prefix+"1", defaultProject, "build", spec))
	requireOK(t, storetest.InsertWorkload(ctx, database, prefix+"2", other, "", spec))

	broken := strings.Replace(spec, `"type"`, `"private-field":1,"type"`, 1)
	requireOK(t, storetest.InsertWorkload(ctx, database, prefix+"3", defaultProject, "", broken))
	requireOK(t, database.Close())
	requireOK(t, stop())

	send, stop := startSignIns(t, &logs, state, values, nil, noProvider())
	status, body := send(get+"1", "")
	want := `{"id":"` + prefix + `1","name":"build","state":"waiting","spec":` + spec + `}`
	gotJSON, wantJSON := jsontext.Value(body), jsontext.Value(want)
	requireOK(t, gotJSON.Canonicalize())
	requireOK(t, wantJSON.Canonicalize())

	if status != http.StatusOK || !bytes.Equal(gotJSON, wantJSON) {
		t.Errorf("after restart: %d %s", status, body)
	}

	checkMissingWorkload(t, send, get)

	status, body = send(get+"3", "")

	requireOK(t, stop())

	logged := logs.String()
	if status != http.StatusInternalServerError || !strings.Contains(body, "internal-error") ||
		!strings.Contains(logged, prefix+"3") || strings.Contains(logged+body, "private-field") {
		t.Errorf("invalid spec: %d %s, logs %s", status, body, logged)
	}
}

func checkMissingWorkload(t *testing.T, send func(string, string) (int, string), get string) {
	t.Helper()

	trace := regexp.MustCompile(`"trace_id":"[0-9a-f]+"`)

	missing := func(number string) string {
		code, answer := send(get+number, "")
		if code != http.StatusNotFound || !strings.Contains(answer, `"code":"not-found"`) {
			t.Errorf("missing: %d %s", code, answer)
		}

		return trace.ReplaceAllString(answer, "")
	}
	if missing("2") != missing("9") {
		t.Error("another project's workload gave a different answer")
	}
}

type reportSave func(context.Context, worker.Report) error

func (save reportSave) SaveWorkerReport(ctx context.Context, report worker.Report) error {
	return save(ctx, report)
}

const reportRoute = "POST /v1/worker-reports"

// Each worker starts its next report while the other's is still open. Removing
// the socket after the first report leaves only the original HTTP/2 connection.
func TestReportDrain(t *testing.T) {
	t.Parallel()

	var requests httpapi.Requests

	ctx := t.Context()
	store, path, err := sqlite.Folder{State: stateFolder(t), Log: nil}.Open(ctx)
	requireOK(t, err)
	t.Cleanup(func() { requireOK(t, store.Close()) })

	started := make(chan struct{}, 2)
	resume := map[string]chan struct{}{"studio": make(chan struct{}), "other": make(chan struct{})}
	save := delayedReports(store, started, resume)
	next, upstream := standIn(t)
	link := serveModels(t, upstream, &requests, &workers.Service{Records: save})
	answer := supervisor(t, link)(http.StatusOK, "one ")
	send := caller(t, unixNetwork, link)
	done := make(chan int, 4)
	worker := func(body string) {
		status, _ := send(reportRoute, body)
		done <- status

		status, _ = send(reportRoute, strings.Replace(body, `"sequence":1`, `"sequence":2`, 1))
		done <- status
	}

	go worker(reportBody)

	waitForReport(t, started)
	requireOK(t, os.Remove(link))

	go worker(strings.NewReplacer("000001", "000002", "studio", "other").Replace(reportBody))

	waitForReport(t, started)

	drained := make(chan struct{})

	requests.Drain(func() { close(drained) })

	for _, permit := range resume {
		permit <- struct{}{}

		waitForReport(t, started)
	}

	if running := requests.Running(); running != 1 {
		t.Errorf("one model and two reports count as %d requests", running)
	}

	finish(t, next, answer)

	waitForReport(t, drained)

	for _, permit := range resume {
		close(permit)
	}

	checkRefusedReport(t, send, path, done)
}

func waitForReport(t *testing.T, done <-chan struct{}) {
	t.Helper()

	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("worker report or server stop took more than five seconds")
	}
}

func checkRefusedReport(
	t *testing.T,
	send func(string, string) (int, string),
	path string,
	done <-chan int,
) {
	t.Helper()

	for range 4 {
		if status := <-done; status != http.StatusOK {
			t.Fatalf("report returned %d", status)
		}
	}

	latest := strings.Replace(reportBody, `"sequence":1`, `"sequence":3`, 1)
	status, body := send(reportRoute, latest)

	if status != http.StatusServiceUnavailable || !strings.Contains(body, "workers-unavailable") {
		t.Errorf("after drain: %d %s", status, body)
	}

	db := storetest.OpenSQL(t, "sqlite", path)

	const unchanged = "SELECT 1 WHERE (SELECT count(*) FROM workers WHERE report_sequence=2)=2"
	requireOK(t, db.QueryRowContext(t.Context(), unchanged).Scan(new(int)))
}

// Block a real save until shutdown cancels it, leaving the other connection
// locked throughout. The server tests have their own PostgreSQL database in CI.
func TestStopDuringReport(t *testing.T) {
	t.Parallel()

	t.Run("SQLite", func(t *testing.T) {
		t.Parallel()

		store, path, err := sqlite.Folder{State: stateFolder(t), Log: nil}.Open(t.Context())
		requireOK(t, err)
		stopDuringReport(t, store, "sqlite", path)
	})
	t.Run("PostgreSQL", func(t *testing.T) {
		t.Parallel()

		path := os.Getenv("AFAKT_TEST_SERVER_POSTGRES")
		if path == "" {
			t.Skip("set AFAKT_TEST_SERVER_POSTGRES")
		}

		store, err := postgres.Open(t.Context(), path)
		requireOK(t, err)
		stopDuringReport(t, store, "pgx", path)
	})
}

func stopDuringReport(t *testing.T, store records.Store, driver, path string) {
	t.Helper()

	ctx, state := t.Context(), stateFolder(t)
	cfg := listenerConfig("127.0.0.1", filepath.Join(state, "api.sock"))
	cfg.Folders.Store, cfg.Folders.Link = state, filepath.Join(state, "link.sock")
	files := serverfiles.New(nil)
	api, err := newAPI(cfg, files)
	requireOK(t, err)

	barrier := failTracking{files, make(chan struct{}), make(chan struct{})}
	api.Files = barrier
	resume, saved := make(chan struct{}), make(chan error, 1)
	save := reportSave(func(ctx context.Context, report worker.Report) error {
		err := store.SaveWorkerReport(ctx, report)
		if report.Sequence == 2 {
			saved <- err

			<-resume // Hold the save past the end of HTTP shutdown.
		}

		return err
	})
	done := make(chan error, 1)

	go func() {
		creator := secrets.NewCreator(nil, nil, nil, nil)
		done <- runServer(ctx, slog.Default(), cfg, secret.Bytes{}, creator, nil, files, api,
			&workers.Service{Records: save})
	}()

	waitForReport(t, barrier.listening)
	db := storetest.OpenSQL(t, driver, path)
	checkReport(t, cfg.Folders.Link, reportBody, 200, "{}")

	lock, err := db.BeginTx(ctx, nil)
	requireOK(t, err)

	defer func() { requireOK(t, lock.Rollback()) }()

	_, err = lock.ExecContext(ctx, "UPDATE workers SET name=name WHERE name='studio'")
	requireOK(t, err)

	answered := postReport(t, cfg.Folders.Link)
	waitForBlockedReport(t, store, driver, lock)

	close(barrier.fail)
	checkReportStop(t, cfg.Folders.Link, answered, saved, done, resume)
	requireOK(t, store.Close())
}

func checkReportStop(t *testing.T, link string, answered <-chan struct{}, saved, done <-chan error,
	resume chan struct{},
) {
	t.Helper()

	// Only a real connection shows that a save outlives HTTP shutdown.
	deadline := time.After(5 * time.Second)
	select {
	case err := <-saved:
		if !errors.Is(err, context.Canceled) {
			t.Errorf("blocked save: %v, want cancellation", err)
		}
	case <-deadline:
		t.Fatal("the API failure didn't cancel the blocked save")
	}

	waitForReport(t, answered)

	_, err := os.Stat(link)
	if !os.IsNotExist(err) {
		t.Errorf("the socket stayed open during the save: %v", err)
	}

	select {
	case err := <-done:
		t.Fatalf("the server left a save behind: %v", err)
	case <-time.After(saveMargin):
		close(resume)
	}

	select {
	case err := <-done:
		if !errors.Is(err, io.ErrClosedPipe) {
			t.Errorf("API failure: %v", err)
		}
	case <-deadline:
		t.Fatal("stop took more than five seconds")
	}
}

func waitForBlockedReport(t *testing.T, store records.Store, driver string, lock *sql.Tx) {
	t.Helper()

	// SQLite has one connection, which the blocked writer holds. PostgreSQL
	// can tell us directly when another transaction waits for this one.
	wait, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()

	if driver == "pgx" {
		const blocked = `SELECT EXISTS (SELECT 1 FROM pg_stat_activity
			WHERE pg_backend_pid() = ANY(pg_blocking_pids(pid)))`

		var waiting bool
		for !waiting {
			requireOK(t, lock.QueryRowContext(wait, blocked).Scan(&waiting))
		}
	} else {
		for wait.Err() == nil {
			probe, end := context.WithTimeout(wait, 20*time.Millisecond)
			busy := !store.Connected(probe)

			end()

			if busy {
				break
			}
		}

		requireOK(t, wait.Err())
	}
}

// A stop can close the real connection before there's an answer.
func postReport(t *testing.T, link string) <-chan struct{} {
	t.Helper()

	body := strings.Replace(reportBody, `"sequence":1`, `"sequence":2`, 1)
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost,
		"http://localhost/v1/worker-reports", strings.NewReader(body))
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

// Fail startup when the API tries to track its socket, with a report already
// saving on link.sock and the parent context still live.
type failTracking struct {
	httpapi.Files

	listening, fail chan struct{}
}

func (f failTracking) Add(string, string) error {
	close(f.listening)
	<-f.fail

	return io.ErrClosedPipe
}

func delayedReports(
	store records.Store,
	started chan<- struct{},
	resume map[string]chan struct{},
) reportSave {
	return func(ctx context.Context, report worker.Report) error {
		started <- struct{}{}

		select {
		case <-resume[report.Name]:
		case <-ctx.Done():
		}

		return store.SaveWorkerReport(ctx, report)
	}
}
