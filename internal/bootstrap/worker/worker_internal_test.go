// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package worker

import (
	"bufio"
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/outbound/temporalserver"
	"go.tbhb.dev/afakt/internal/adapter/outbound/vmprovider"
	"go.tbhb.dev/afakt/internal/config"
	"go.tbhb.dev/afakt/internal/domain/agentrun"
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/driver/files"
	"go.tbhb.dev/afakt/internal/driver/files/host"
	programs "go.tbhb.dev/afakt/internal/driver/programs/host"
)

const source, name, mac = "test", "alpha", "darwin_arm64"

// start runs a worker as on a Mac. It returns the lines of its log, and how it ended.
func start(
	ctx context.Context, cfg config.Config, lookup func(string) (string, bool),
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
		err := run(lookup, mac)(ctx, slog.New(slog.NewTextHandler(writer, nil)), cfg)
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

	lock, err := host.New().TryLock(path, files.Exclusive)
	if err != nil || lock == nil {
		t.Fatal(err)

		return nil // for nilaway, which doesn't see that Fatal ends the test
	}

	return lock.Unlock
}

// Safety: a named worker reaches Temporal only once no supervisor holds its slot.
func TestRunNamed(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	var cfg config.Config

	address, dialed := standIn(ctx, t)
	cfg.Source, cfg.WorkerName = source, name
	cfg.TemporalAddress, cfg.TemporalNamespace = address, "ns"

	assets := t.TempDir()
	release := holdSlot(t, filepath.Join(assets, "local", ".worker-alpha"))
	lines, ended := start(ctx, cfg, settings(assets))

	line := <-lines
	if !strings.HasSuffix(line, ` msg="worker slot check" workload=held`) {
		t.Fatalf("logged %q", line)
	}

	select {
	case <-dialed:
		t.Fatal("the worker dialed Temporal while its slot was held")
	default:
	}

	err := release()
	if err != nil {
		t.Fatal(err)
	}

	select {
	case <-dialed:
	case err = <-ended:
		t.Fatalf("ended without dialing Temporal: %v", err)
	}

	cancel()

	err = <-ended
	if err == nil || !strings.HasPrefix(err.Error(), "worker: dial Temporal: ") {
		t.Fatal(err)
	}
}

// await reads the log up to a line that ends like this.
func await(t *testing.T, lines <-chan string, end string) {
	t.Helper()

	for line := range lines {
		if strings.HasSuffix(line, end) {
			return
		}
	}

	t.Fatalf("the worker ended without logging %q", end)
}

func newLaunch(launchID string) workload.AgentLaunch {
	return workload.AgentLaunch{
		LaunchID: launchID, Worker: name, Harness: "claude", LLMProfile: "claude-code:primary",
		ImageDigest: "sha256:" + strings.Repeat("a", 64), Prompt: "hi",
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
	if err != nil || result.Outcome != agentrun.Failed || result.Reason != "workload-not-started" {
		t.Fatalf("%s: %+v, %v", launchID, result, err)
	}
}

// Safety and liveness: after a launch, the next one waits until no supervisor holds the
// slot, and then it runs.
func TestRunSecondSlot(t *testing.T) {
	t.Parallel()

	const first, second = "agent_launch_01jzzzzzzzzzzzzzzzzzzzzzza", "agent_launch_01jzzzzzzzzzzzzzzzzzzzzzzb"

	// Without the deadline, a worker that never waits would hang this test.
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()

	temporal, err := temporalserver.Open(ctx, "", "", "second-slot")
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(temporal.Stop)

	var cfg config.Config

	cfg.Source, cfg.WorkerName = source, name
	cfg.TemporalAddress, cfg.TemporalNamespace = temporal.Address(), temporal.Namespace()

	assets, starter := t.TempDir(), temporal.AgentStarter()
	lines, ended := start(ctx, cfg, settings(assets))

	const own = " service=worker source=test worker=alpha "

	await(t, lines, own+"task_queue=agents/alpha")

	// The slot was free until now, so only the wait after the first launch meets the lock.
	release := holdSlot(t, filepath.Join(assets, "local", ".worker-alpha"))

	submit(ctx, t, starter, first)
	refused(ctx, t, starter, first)
	await(t, lines, ` msg="worker slot check"`+own+"workload=held")

	submit(ctx, t, starter, second)

	soon, stop := context.WithTimeout(ctx, 2*time.Second)
	defer stop()

	_, err = starter.Result(soon, second)
	if !errors.Is(err, workload.ErrLaunchPending) {
		t.Fatalf("the second launch didn't wait for the slot: %v", err)
	}

	err = release()
	if err != nil {
		t.Fatal(err)
	}

	refused(ctx, t, starter, second)
	cancel()

	err = <-ended
	if err != nil {
		t.Fatal(err)
	}
}

// Safety: a lost run says that its workload may still run, unless the workload is gone.
func TestRemoval(t *testing.T) {
	t.Parallel()

	unsupported := programs.Driver{}.CheckWorkloads()
	if unsupported != nil {
		t.Skip(unsupported)
	}

	assets := t.TempDir()

	var (
		cfg      config.Config
		provider vmprovider.Provider
	)

	cfg.WorkerName, provider.State = name, filepath.Join(assets, "local")
	harness := connect(settings(assets), mac, cfg, slog.New(slog.DiscardHandler)).Harness

	for workloadID, record := range map[string]string{
		"gone": "", "kept": `{"Spec":{"Labels":{"afakt.workload":"kept"}}}`, "damaged": "{",
	} {
		if record != "" {
			dir := provider.Folder(workloadID)

			err := errors.Join(os.MkdirAll(dir, 0o700),
				os.WriteFile(filepath.Join(dir, "exited"), []byte("5"), 0o600),
				os.WriteFile(filepath.Join(dir, "spec"), []byte(record), 0o600))
			if err != nil {
				t.Fatal(err)
			}
		}

		var lost workload.AgentResult

		lost.WorkloadID, lost.Outcome, lost.Reason = workloadID, agentrun.Lost, "exit-unknown"
		harness.Run = func(context.Context, workload.AgentLaunch) workload.AgentResult { return lost }

		result, err := harness.RunHarness(
			t.Context(),
			newLaunch("agent_launch_01jzzzzzzzzzzzzzzzzzzzzzzz"),
		)
		if err != nil ||
			strings.HasSuffix(result.Reason, "-workload-may-still-run") == (workloadID == "gone") {
			t.Errorf("%s: %+v, %v", workloadID, result, err)
		}
	}
}
