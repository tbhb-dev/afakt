// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package worker

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"maps"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/inbound/temporalworker"
	"go.tbhb.dev/afakt/internal/adapter/outbound/hostresources"
	"go.tbhb.dev/afakt/internal/adapter/outbound/temporalserver"
	"go.tbhb.dev/afakt/internal/adapter/outbound/vmprovider/local"
	"go.tbhb.dev/afakt/internal/app/workerreport"
	"go.tbhb.dev/afakt/internal/config"
	"go.tbhb.dev/afakt/internal/domain/agent"
	"go.tbhb.dev/afakt/internal/domain/worker"
	"go.tbhb.dev/afakt/internal/driver/files"
	"go.tbhb.dev/afakt/internal/driver/folders"
	programs "go.tbhb.dev/afakt/internal/driver/programs/host"
	"go.tbhb.dev/afakt/internal/support/testkit"
)

const source, name, mac = "test", "alpha", "darwin_arm64"

// start runs a worker as on a Mac. It returns the lines of its log, and how it ended.
func start(
	ctx context.Context, cfg config.Config, lookup func(string) (string, bool),
) (<-chan string, <-chan error) {
	return startOn(ctx, mac, cfg, lookup)
}

// startOn is start on any platform.
func startOn(
	ctx context.Context, platform string, cfg config.Config, lookup func(string) (string, bool),
) (<-chan string, <-chan error) {
	lines, ended := make(chan string, 64), make(chan error, 1)
	reader, writer := io.Pipe()

	go func() {
		defer close(lines)

		for scanner := bufio.NewScanner(reader); scanner.Scan(); {
			lines <- scanner.Text()
		}
	}()

	go func() {
		err := run(lookup, platform)(ctx, slog.New(slog.NewTextHandler(writer, nil)), cfg)
		ended <- errors.Join(err, writer.Close())
	}()

	return lines, ended
}

// settings give a worker folders of its own.
func settings(assets string) func(string) (string, bool) {
	env := map[string]string{
		"HOME": assets, "XDG_RUNTIME_DIR": "/tmp", "AFAKT_STORAGE_ASSETS": assets,
	}

	return func(variable string) (string, bool) {
		value, ok := env[variable]

		return value, ok
	}
}

// A worker without a name only answers health checks. It reads no settings for workloads,
// and a nil lookup would show that it does.
func TestRunUnnamed(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	var cfg config.Config

	cfg.Source = source
	lines, ended := start(ctx, cfg, nil)

	line := <-lines
	_, address, found := strings.Cut(line, " service=worker source=test address=127.0.0.1:")

	port, err := strconv.ParseUint(address, 10, 16)
	if !found || err != nil {
		t.Fatalf("logged %q: %v", line, err)
	}

	request, err := http.NewRequestWithContext(
		ctx, http.MethodGet, "http://127.0.0.1:"+address+"/healthz", nil,
	)
	if err != nil {
		t.Fatal(err)
	}

	answer, err := http.DefaultClient.Do(request)
	if err != nil || answer == nil {
		t.Fatal(err)

		return // for nilaway, which doesn't see that Fatal ends the test
	}

	_ = answer.Body.Close()

	// A second worker can't have the port of the first.
	cfg.Port = uint16(port)
	_, refused := start(ctx, cfg, nil)

	err = <-refused
	if answer.StatusCode != http.StatusOK || err == nil ||
		!strings.HasPrefix(err.Error(), "worker: listen on port "+address) {
		t.Fatalf("health %d, on a port in use: %v", answer.StatusCode, err)
	}

	cancel()

	err = <-ended
	if err != nil {
		t.Fatal(err)
	}
}

// standIn takes one connection in Temporal's place and never answers. The channel closes
// once a worker has dialed.
func standIn(ctx context.Context, t *testing.T) (string, <-chan struct{}) {
	t.Helper()

	var listen net.ListenConfig

	listener, err := listen.Listen(ctx, "tcp4", "127.0.0.1:0")
	if err != nil || listener == nil {
		t.Fatal(err)

		return "", nil // for nilaway, which doesn't see that Fatal ends the test
	}

	t.Cleanup(func() { _ = listener.Close() })

	dialed := make(chan struct{})

	go func() {
		conn, failed := listener.Accept()
		if failed != nil || conn == nil {
			return
		}

		close(dialed)
		<-ctx.Done()

		_ = conn.Close()
	}()

	return listener.Addr().String(), dialed
}

// holdSlot takes the place of a supervisor that still runs the workload named held.
func holdSlot(t *testing.T, path string) func() error {
	t.Helper()

	err := errors.Join(
		os.MkdirAll(filepath.Dir(path), 0o700),
		os.WriteFile(path, []byte("held"), 0o600),
	)
	if err != nil {
		t.Fatal(err)
	}

	lock, err := files.TryLock(path, files.Exclusive)
	if err != nil || lock == nil {
		t.Fatal(err)

		return nil // for nilaway, which doesn't see that Fatal ends the test
	}

	return lock.Unlock
}

// readiness is the Ready condition of a report: its status and its reason.
func readiness(body []byte) string {
	var got struct {
		Conditions []map[string]string `json:"conditions"`
	}

	err := json.Unmarshal(body, &got)
	if err != nil || len(got.Conditions) != 1 {
		return string(body)
	}

	return got.Conditions[0]["status"] + " " + got.Conditions[0]["reason"]
}

// Safety and liveness: a worker that was renamed and restarted while an old launch still
// runs reaches Temporal only once that has ended. Meanwhile it reports at once that it's
// busy, answers its health check, and gets ready soon after the old lock is free.
// A lock without a holder doesn't block it. This test waits in real time, because the
// sockets and the locks are real.
func TestRunRenamed(t *testing.T) {
	t.Parallel()

	if strings.HasPrefix(programs.Driver{}.Platform(), "windows") {
		t.Skip("link.sock needs a Unix socket")
	}

	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()

	cfg, _ := named(ctx, t)
	cfg.Source = source

	folder, _ := killFolder(t)
	state := filepath.Join(folder, "local")
	release := holdSlot(t, filepath.Join(state, ".worker-before"))

	err := os.WriteFile(filepath.Join(state, ".worker-gone"), []byte("ended"), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	bodies := make(chan []byte, 16)
	serveBodies(t, folder, bodies)

	const own = ` service=worker source=test worker=alpha`

	lines, ended := start(ctx, cfg, settings(folder))
	await(t, lines, ` msg="worker slot check"`+own+" workload=held")

	health := ""

	for !strings.Contains(health, " address=") {
		health = await(t, lines, "")
	}

	checkBusy(ctx, t, health, nextBody(ctx, t, bodies))

	freed := time.Now()

	err = release()
	if err != nil {
		t.Fatal(err)
	}

	awaitPolling(t, lines, ` msg="worker slot free"`+own)

	for got := ""; got != "true "; { // The next report is ten seconds away at most.
		got = readiness(nextBody(ctx, t, bodies))
	}

	if took := time.Since(freed); took > 20*time.Second {
		t.Errorf("ready only %s after the lock was free", took)
	}

	cancel()

	err = <-ended
	if err != nil {
		t.Fatal(err)
	}
}

// nextBody waits for the worker's next report until ctx ends.
func nextBody(ctx context.Context, t *testing.T, bodies <-chan []byte) []byte {
	t.Helper()

	select {
	case body := <-bodies:
		return body
	case <-ctx.Done():
		t.Fatal("no report in time")

		return nil
	}
}

// checkBusy wants the health check of the log line to answer, and a report that says that
// an old workload has the slot.
func checkBusy(ctx context.Context, t *testing.T, line string, report []byte) {
	t.Helper()

	_, address, _ := strings.Cut(line, " address=")

	_, err := testkit.Get(ctx, address, "/healthz")
	if got := readiness(report); err != nil || got != "false LegacyWorkloadBusy" {
		t.Fatalf("while the old workload runs: health %v, reported %q", err, got)
	}
}

// awaitPolling reads the log until the worker polls, which it may only after a line that
// ends like free.
func awaitPolling(t *testing.T, lines <-chan string, free string) {
	t.Helper()

	line := await(t, lines, "")
	for !strings.HasSuffix(line, free) {
		if strings.Contains(line, "task_queue=") {
			t.Fatalf("polled while an old workload ran: %s", line)
		}

		line = await(t, lines, "")
	}

	await(t, lines, "task_queue=agents/alpha")
}

// await reads the log up to a line that ends like this.
func await(t *testing.T, lines <-chan string, end string) string {
	t.Helper()

	for line := range lines {
		if strings.HasSuffix(line, end) {
			return line
		}
	}

	t.Fatalf("the worker ended without logging %q", end)

	return ""
}

func newLaunch(launchID string) agent.Launch {
	return agent.Launch{
		LaunchID: launchID, Worker: name, Harness: "claude", LLMProfile: "claude-code:primary",
		ImageDigest: "sha256:" + strings.Repeat("a", 64), Prompt: "hi", TimeLimitSeconds: 60,
	}
}

func submit(
	ctx context.Context, t *testing.T, starter temporalserver.AgentStarter, launchID string,
) {
	t.Helper()

	err := starter.Start(ctx, newLaunch(launchID))
	if err != nil {
		t.Fatal(err)
	}
}

// refused waits for the result of a launch. No server has made the socket for the models
// here, so the worker refuses each launch before it makes a file.
func refused(
	ctx context.Context, t *testing.T, starter temporalserver.AgentStarter, launchID string,
) {
	t.Helper()

	result, err := starter.Result(ctx, launchID)
	if err != nil || result.Outcome != agent.Failed || result.Reason != "workload-not-started" {
		t.Fatalf("%s: %+v, %v", launchID, result, err)
	}
}

// repositoryLog gives the reason of each launch that got no repository.
type repositoryLog struct {
	slog.Handler

	reasons chan string
}

func (r repositoryLog) Handle(_ context.Context, record slog.Record) error {
	if record.Message == "no repository for an agent launch" {
		record.Attrs(func(attr slog.Attr) bool {
			if attr.Key == "reason" {
				r.reasons <- attr.Value.String()
			}

			return true
		})
	}

	return nil
}

func (r repositoryLog) WithAttrs([]slog.Attr) slog.Handler { return r }

func (repositoryLog) Enabled(context.Context, slog.Level) bool { return true }

// program is a line of the log of the afakt-server program.
type program struct {
	Address   string `json:"address"`
	Temporal  string `json:"temporal"`
	Namespace string `json:"namespace"`
}

// serveProgram runs the afakt-server program with its files in folder, and returns once it
// listens on the socket. The function it returns kills the process.
func serveProgram(ctx context.Context, t *testing.T, folder, socket string) (program, func()) {
	t.Helper()

	path, err := filepath.Abs(os.Getenv("AFAKT_SERVER_TEST_BINARY"))
	if err != nil {
		t.Fatal(err)
	}

	// Not exec.Command, which the linter refuses for a path in a variable.
	cmd := new(exec.Cmd)
	cmd.Path, cmd.Args = path, []string{path, "--port=0", "--no-user-config"}
	cmd.Env = []string{
		"HOME=" + folder, "AFAKT_STORAGE_ASSETS=" + folder,
		"AFAKT_CONFIG=" + filepath.Join(folder, "afakt.toml"),
	}

	logs, err := cmd.StderrPipe()
	if err == nil {
		err = cmd.Start()
	}

	if err != nil {
		t.Fatal(err)
	}

	kill := func() {
		_ = cmd.Process.Kill() // With SIGKILL. The second time, it has ended.
		_ = cmd.Wait()         // It reports the kill.
	}
	t.Cleanup(kill)
	// A server that hangs before it listens ends with the test's time.
	stopLimit := context.AfterFunc(ctx, func() { _ = cmd.Process.Kill() })
	defer stopLimit()

	var (
		text  strings.Builder
		entry program
	)

	for lines := bufio.NewScanner(logs); entry.Address != socket && lines.Scan(); {
		_, _ = text.WriteString(lines.Text() + "\n")
		_ = json.Unmarshal(lines.Bytes(), &entry) // A line that isn't JSON changes nothing.
	}

	if entry.Address != socket {
		t.Fatalf("the server ended:\n%s", &text)
	}

	go func() { _, _ = io.Copy(io.Discard, logs) }() // So that it never waits.

	return entry, kill
}

// readResult asks the API on the socket how a launch ended, until it has.
func readResult(ctx context.Context, t *testing.T, socket, launchID string) string {
	t.Helper()

	var (
		dialer    net.Dialer
		transport http.Transport
	)

	transport.DisableKeepAlives = true
	transport.DialContext = func(ctx context.Context, _, _ string) (net.Conn, error) {
		return dialer.DialContext(ctx, "unix", socket)
	}

	for {
		request, err := http.NewRequestWithContext(ctx, http.MethodGet,
			"http://localhost/api/v1/agent-launches/"+launchID+"/result", http.NoBody)
		if err != nil {
			t.Fatal(err)
		}

		response, err := transport.RoundTrip(request)
		if err != nil || response == nil {
			t.Fatal(err)

			return "" // for nilaway, which doesn't see that Fatal ends the test
		}

		body, err := io.ReadAll(response.Body)
		_ = response.Body.Close()

		switch {
		case err != nil:
			t.Fatal(err)
		case response.StatusCode == http.StatusOK:
			return string(body)
		case response.StatusCode == http.StatusServiceUnavailable:
			// A busy computer can take Temporal more than the second that it gets.
			<-time.After(50 * time.Millisecond)
		case response.StatusCode != http.StatusAccepted: // The API waits before this one.
			t.Fatalf("%s: %s: %s", launchID, response.Status, body)
		}
	}
}

// launcher submits to the server's Temporal what the API submits after its checks. One
// check needs a secret in the keychain of a Mac.
func launcher(
	ctx context.Context, t *testing.T, server program,
) func(launchID, prompt, commit string) {
	t.Helper()

	temporal, err := temporalserver.Open(
		ctx, server.Temporal, server.Namespace, "test", "", slog.New(slog.DiscardHandler),
	)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(temporal.Stop)

	return func(launchID, prompt, commit string) {
		t.Helper()

		launch := newLaunch(launchID)
		launch.Prompt, launch.RepositoryCommit = prompt, commit

		err := temporal.AgentStarter().Start(ctx, launch)
		if err != nil {
			t.Fatal(err)
		}
	}
}

// standInHarness stands in for a harness, which needs a virtual machine. The prompt "wait"
// runs until release closes, and "end" ends at once. Other prompts go to run, the worker's
// own way, which ends before a virtual machine here.
func standInHarness(
	run func(context.Context, agent.Launch) agent.Result, started chan<- struct{},
	release <-chan struct{},
) func(context.Context, agent.Launch) agent.Result {
	return func(ctx context.Context, launch agent.Launch) agent.Result {
		switch launch.Prompt {
		case "wait":
			close(started)

			select {
			case <-release:
			case <-ctx.Done():
				var none agent.Result // The worker gave up, so the launch doesn't succeed.

				return none
			}
		case "end":
		default:
			return run(ctx, launch)
		}

		var result agent.Result

		result.Outcome, result.ExitCode, result.Stdout = agent.Succeeded, new(int), launch.Prompt

		return result
	}
}

// killFolder returns a folder for a server and a worker, and the path of the server's
// socket, which the folder's configuration names.
func killFolder(t *testing.T) (string, string) {
	t.Helper()

	// Not t.TempDir, because Bazel's own folder is too long for a socket.
	folder := filepath.Join("/tmp", "afakt"+rand.Text())

	err := os.Mkdir(folder, 0o700)
	if err == nil {
		t.Cleanup(func() { _ = os.RemoveAll(folder) })

		folder, err = filepath.EvalSymlinks(folder) // On a Mac, /tmp is a link.
	}

	if err != nil {
		t.Fatal(err)
	}

	socket := filepath.Join(folder, "s")

	err = os.WriteFile(filepath.Join(folder, "afakt.toml"),
		fmt.Appendf(nil, "[server]\nsocket = %q\n", socket), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	return folder, socket
}

// runWorker starts the named worker of the server, with a stand-in for its harness. The
// function it returns stops the worker, which must have run until then.
func runWorker(
	ctx context.Context, t *testing.T, server program, folder string, log *slog.Logger,
	started chan<- struct{}, release <-chan struct{},
) func() {
	t.Helper()

	var cfg config.Config

	cfg.Source, cfg.WorkerName = source, name
	cfg.TemporalAddress, cfg.TemporalNamespace = server.Temporal, server.Namespace

	options, _, harness := connect(ctx, settings(folder), mac, cfg, log)
	harness.Run = standInHarness(harness.Run, started, release)

	polls, stop := context.WithCancel(ctx)
	t.Cleanup(stop)

	// In place of the health checks that a worker answers until ctx ends.
	serve := func(ctx context.Context) error {
		<-ctx.Done()

		return nil
	}
	stopped := make(chan error, 1)

	go func() { stopped <- temporalworker.Run(polls, options, serve) }()

	return func() {
		t.Helper()

		select {
		case err := <-stopped:
			t.Fatalf("the worker ended: %v", err)
		default:
		}

		stop()

		err := <-stopped
		if err != nil {
			t.Fatal(err)
		}
	}
}

// Safety and liveness: a worker runs on while the server is killed and starts again at
// once with the same folder. Launches from before keep their results or get one, and the
// worker takes new ones. After more than some seconds without a server, the worker ends a
// running harness, and its launch is lost.
func TestServerKilled(t *testing.T) {
	t.Parallel()

	if strings.HasPrefix(programs.Driver{}.Platform(), "windows") {
		t.Skip("The API reads launches only on a Unix socket.")
	}

	const (
		ended   = "agent_launch_01jzzzzzzzzzzzzzzzzzzzzzza"
		running = "agent_launch_01jzzzzzzzzzzzzzzzzzzzzzzb"
		queued  = "agent_launch_01jzzzzzzzzzzzzzzzzzzzzzzc"
		later   = "agent_launch_01jzzzzzzzzzzzzzzzzzzzzzzd"
	)

	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()

	folder, socket := killFolder(t)
	first, kill := serveProgram(ctx, t, folder, socket)
	log := repositoryLog{slog.DiscardHandler, make(chan string, 4)}
	started, release := make(chan struct{}), make(chan struct{})

	end := runWorker(ctx, t, first, folder, slog.New(log), started, release)

	submit := launcher(ctx, t, first)
	submit(ended, "end", "")

	before := readResult(ctx, t, socket, ended)

	submit(running, "wait", "")
	<-started
	submit(queued, "real", "")
	kill()

	second, _ := serveProgram(ctx, t, folder, socket)
	if second.Temporal != first.Temporal || second.Namespace != first.Namespace {
		t.Fatalf("the server moved from %+v to %+v", first, second)
	}

	if after := readResult(ctx, t, socket, ended); after != before ||
		!strings.Contains(after, `"outcome":"succeeded"`) {
		t.Errorf("the ended launch had %s, and now has %s", before, after)
	}

	// For a repository, the worker asks over the server's socket for model requests.
	launcher(ctx, t, second)(later, "real", strings.Repeat("b", 40))
	close(release)

	for launchID, want := range map[string]string{
		running: `"outcome":"succeeded"`, queued: `"reason":"workload-not-started"`,
		later: `"reason":"repository-unavailable"`,
	} {
		if got := readResult(ctx, t, socket, launchID); !strings.Contains(got, want) {
			t.Errorf("%s: want %s in %s", launchID, want, got)
		}
	}

	// The server answered there, because it knows no repository for this launch.
	if reason := <-log.reasons; !strings.Contains(reason, "status 404") {
		t.Errorf("the worker's link to the server: %s", reason)
	}

	end()
}

func named(ctx context.Context, t *testing.T) (config.Config, temporalserver.AgentStarter) {
	t.Helper()

	temporal, err := temporalserver.Open(ctx, "", "", t.Name(), "", slog.Default())
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(temporal.Stop)

	var cfg config.Config

	cfg.WorkerName, cfg.Version = name, "dev"
	cfg.TemporalAddress, cfg.TemporalNamespace = temporal.Address(), temporal.Namespace()

	return cfg, temporal.AgentStarter()
}

// firstLines reads the log until the worker listens, polls, and has failed to open its
// identity, in any order. It returns the address of the health check and that failure.
func firstLines(t *testing.T, lines <-chan string) (string, string) {
	t.Helper()

	var address, unresolved string

	polls := false

	for line := range lines {
		if _, found, ok := strings.Cut(line, " address="); ok {
			address = found
		}

		if strings.Contains(line, "state=unresolved") {
			unresolved = line
		}

		polls = polls || strings.HasSuffix(line, "task_queue=agents/alpha")
		if polls && address != "" && unresolved != "" {
			return address, unresolved
		}
	}

	t.Fatal("the worker ended")

	return "", ""
}

// Real sockets show that health and Temporal both work during the fault, and
// while each report fails.
func TestRunIdentity(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()

	cfg, starter := named(ctx, t)
	assets := t.TempDir()
	path := filepath.Join(assets, "local", "worker.json")

	err := os.MkdirAll(path, 0o700)
	if err != nil {
		t.Fatal(err)
	}

	lines, ended := start(ctx, cfg, settings(assets))
	address, unresolved := firstLines(t, lines)

	_, err = testkit.Get(ctx, address, "/healthz")
	if err != nil {
		t.Fatalf("health: %v, log: %s", err, unresolved)
	}

	const launch = "agent_launch_01jzzzzzzzzzzzzzzzzzzzzzza"

	submit(ctx, t, starter, launch)
	refused(ctx, t, starter, launch)

	err = os.Remove(path)
	if err != nil {
		t.Fatal(err)
	}

	checkMissingLink(ctx, t, address, lines, starter, cancel)

	err = <-ended
	if err != nil {
		t.Fatal(err)
	}
}

func checkMissingLink(ctx context.Context, t *testing.T, address string, lines <-chan string,
	starter temporalserver.AgentStarter, cancel context.CancelFunc,
) {
	t.Helper()

	line := await(t, lines, `source="open worker identity"`)
	if !strings.Contains(line, "state=ended") {
		t.Fatalf("after repair: %s", line)
	}

	line = <-lines

	_, err := testkit.Get(ctx, address, "/healthz")
	if err != nil || !strings.Contains(line, `level=WARN msg="worker report failed"`) ||
		!strings.Contains(line, "No afakt server answers") {
		t.Fatalf("health: %v, log: %s", err, line)
	}

	const launch = "agent_launch_01jzzzzzzzzzzzzzzzzzzzzzzb"

	submit(ctx, t, starter, launch)
	refused(ctx, t, starter, launch)
	cancel()

	// The same error gets one line, however often the worker tries.
	for line := range lines {
		if strings.Contains(line, "worker report failed") {
			t.Errorf("second warning: %s", line)
		}
	}
}

// send stands in for what sends a report.
type send func(context.Context, worker.Report) error

func (s send) Report(ctx context.Context, report worker.Report) (worker.Answer, error) {
	var none worker.Answer

	return none, s(ctx, report)
}

// Safety and liveness: a worker that starts without link.sock takes launches and
// answers its health check, and its report arrives once a server opens the socket,
// without a restart of the worker. This test waits the ten seconds in real time,
// because the sockets are real.
func TestRunReport(t *testing.T) {
	t.Parallel()

	if strings.HasPrefix(programs.Driver{}.Platform(), "windows") {
		t.Skip("link.sock needs a Unix socket")
	}

	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()

	cfg, starter := named(ctx, t)
	cfg.Source = source
	folder, _ := killFolder(t)
	lines, ended := start(ctx, cfg, settings(folder))

	const own = ` service=worker source=test worker=alpha`

	address, failed := firstReport(t, lines)

	const launch = "agent_launch_01jzzzzzzzzzzzzzzzzzzzzzza"

	submit(ctx, t, starter, launch)
	refused(ctx, t, starter, launch)

	_, err := testkit.Get(ctx, address, "/healthz")
	if err != nil || !strings.Contains(failed, "No afakt server answers") {
		t.Fatalf("health: %v, log: %s", err, failed)
	}

	sequences := serveReports(t, folder)

	await(t, lines, `msg="server acknowledged worker report"`+own)

	if sequence := <-sequences; sequence < 2 {
		t.Errorf("sequence %d, want a later attempt", sequence)
	}

	cancel()

	err = <-ended
	if err != nil {
		t.Fatal(err)
	}
}

// firstReport reads the log until it has the health check's address and a warning
// about a report. Either can finish first.
func firstReport(t *testing.T, lines <-chan string) (string, string) {
	t.Helper()

	var address, failed string

	for line := range lines {
		if _, found, ok := strings.Cut(line, " address="); ok {
			address = found
		}

		if strings.Contains(line, `level=WARN msg="worker report failed"`) {
			failed = line
		}

		if address != "" && failed != "" {
			return address, failed
		}
	}

	t.Fatal("the worker ended")

	return "", ""
}

// serveReports stands in for the server on link.sock, and passes on the sequence
// of each report.
func serveReports(t *testing.T, folder string) <-chan int {
	t.Helper()

	sequences := make(chan int, 16)

	listenLink(t, folder, func(writer http.ResponseWriter, req *http.Request) {
		var got struct {
			ID       string `json:"id"`
			Run      int    `json:"run"`
			Sequence int    `json:"sequence"`
		}

		var saved struct {
			ID  string `json:"id"`
			Run int    `json:"run"`
		}

		data, read := fs.ReadFile(os.DirFS(folder), "local/worker.json")
		decode := json.NewDecoder(req.Body).Decode(&got)
		err := errors.Join(read, json.Unmarshal(data, &saved), decode)

		if err != nil || got.ID != saved.ID || got.ID == "" || got.Run != saved.Run ||
			got.Run != 1 {
			t.Errorf("report %+v, file %+v, %v", got, saved, err)
		}

		_, _ = io.WriteString(writer, "{}")

		select {
		case sequences <- got.Sequence:
		default:
		}
	})

	return sequences
}

// listenLink serves handler on the link.sock of the server with this folder.
func listenLink(t *testing.T, folder string, handler http.HandlerFunc) {
	t.Helper()

	err := os.MkdirAll(filepath.Join(folder, "run"), 0o700)
	if err != nil {
		t.Fatal(err)
	}

	listener, err := net.ListenUnix("unix", &net.UnixAddr{
		Name: filepath.Join(folder, "run", "link.sock"), Net: "unix",
	})
	if err != nil {
		t.Fatal(err)
	}

	var server http.Server

	server.Handler = handler
	server.Protocols = new(http.Protocols)
	server.Protocols.SetUnencryptedHTTP2(true)

	go func() { _ = server.Serve(listener) }()

	t.Cleanup(func() { _ = server.Close() })
}

// Safety and liveness: a named worker on Linux reports that it takes no launches,
// and never dials Temporal. Windows has no named worker.
func TestRunLinux(t *testing.T) {
	t.Parallel()

	if strings.HasPrefix(programs.Driver{}.Platform(), "windows") {
		t.Skip("link.sock needs a Unix socket")
	}

	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()

	var cfg config.Config

	address, dialed := standIn(ctx, t)
	cfg.Source, cfg.WorkerName, cfg.Version = source, name, "dev"
	cfg.TemporalAddress, cfg.TemporalNamespace = address, "ns"
	cfg.Worker.ReservedCPUs = 1

	folder, _ := killFolder(t)
	bodies := make(chan []byte, 1)
	serveBodies(t, folder, bodies)

	lines, ended := startOn(ctx, "linux_amd64", cfg, settings(folder))

	const own = ` service=worker source=test worker=alpha`

	await(t, lines, `msg="server acknowledged worker report"`+own)

	checkNotReady(t, <-bodies)
	cancel()

	err := <-ended
	if err != nil {
		t.Fatal(err)
	}

	select {
	case <-dialed:
		t.Error("the worker dialed Temporal")
	default:
	}

	// Its own limit, so that a worker that runs on fails the test and doesn't hang it.
	refusing, stop := context.WithTimeout(t.Context(), 10*time.Second)
	defer stop()

	_, ended = startOn(refusing, "windows_amd64", cfg, settings(folder))

	err = <-ended
	if err == nil || !strings.Contains(err.Error(), "doesn't support a named worker") {
		t.Errorf("on Windows: %v", err)
	}
}

// checkNotReady wants the report of a worker on Linux, with this computer's size
// and one processor kept for its owner.
func checkNotReady(t *testing.T, body []byte) {
	t.Helper()

	var got struct {
		Labels      map[string]string   `json:"labels"`
		Conditions  []map[string]string `json:"conditions"`
		Capacity    map[string]any      `json:"capacity"`
		Allocatable map[string]any      `json:"allocatable"`
	}

	err := json.Unmarshal(body, &got)
	want := map[string]string{"type": "Ready", "status": "false", "reason": "TakesNoLaunchesYet"}
	// JSON numbers are float64. Without a reserve of memory, all of it is free.
	cpus := float64(runtime.NumCPU())
	all, free := got.Capacity, got.Allocatable

	if err != nil || got.Labels["os"] != "linux" || len(got.Conditions) != 1 ||
		!maps.Equal(got.Conditions[0], want) || all["cpus"] != cpus || all["memory"] == "0B" ||
		free["cpus"] != cpus-1 || free["memory"] != all["memory"] || free["workloads"] != 1.0 {
		t.Errorf("reported %s, %v", body, err)
	}
}

// serveBodies stands in for the server on link.sock, and passes on the first
// report as it came.
func serveBodies(t *testing.T, folder string, bodies chan<- []byte) {
	t.Helper()

	listenLink(t, folder, func(writer http.ResponseWriter, req *http.Request) {
		body, err := io.ReadAll(req.Body)
		if err != nil {
			t.Error(err)
		}

		_, _ = io.WriteString(writer, "{}")

		select {
		case bodies <- body:
		default:
		}
	})
}

func TestServeFailure(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "worker.lock")
		release := holdSlot(t, path)
		sending := make(chan struct{})

		var reporter workerreport.Reporter

		reporter.Open = func(context.Context) (*workerreport.Identity, error) {
			return &workerreport.Identity{ID: "held", Run: 1, Renew: nil, Close: release}, nil
		}
		reporter.Host = hostresources.Host{}
		lookup := settings(t.TempDir())
		reporter.Folders = local.Server{Folders: func(ctx context.Context) (folders.Folders, error) {
			return config.ManagedFolders(ctx, lookup)
		}}
		reporter.Sender = send(func(ctx context.Context, _ worker.Report) error {
			close(sending)
			<-ctx.Done()

			_, err := files.TryLock(path, files.Exclusive)
			if !errors.Is(err, files.ErrLocked) {
				t.Errorf("lock during report: %v", err)
			}

			return ctx.Err()
		})
		err := serve(t.Context(), slog.Default(), reporter, func() error {
			<-sending

			return os.ErrExist
		})

		lock, failed := files.TryLock(path, files.Exclusive)
		if !errors.Is(err, os.ErrExist) || failed != nil || lock == nil || lock.Unlock() != nil {
			t.Fatalf("serve: %v, lock: %v", err, failed)
		}
	})
}
