// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/folders/folderstest"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/process"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/sockets"
	sdk "go.tbhb.dev/afakt/sdk/go"
)

// absolute makes path absolute on the system that the test runs on: Windows needs a drive.
func absolute(path string) string {
	return filepath.VolumeName(os.TempDir()) + filepath.FromSlash(path)
}

func testDataDirFlag() string { return "--data-dir=" + absolute("/tmp/afw") }

func testLinkFlag() string { return "--link-socket=" + absolute("/tmp/afw/link.sock") }

const (
	testNameFlag    = "--name=worker-1"
	testWorker2Flag = "--name=worker-2"
	testHealthFlag  = "--health-address=127.0.0.1:0"
)

const testWorkerName = "worker-1"

// The made-up paths that the tests put into the environment.
func envDir() string   { return absolute("/tmp/env-dir") }
func envLink() string  { return absolute("/tmp/env-dir/link.sock") }
func envImage() string { return absolute("/tmp/env-vm.tar") }

// The other made-up settings.
const (
	envHealth = "127.0.0.1:9001"
	envFormat = "text"
)

var errProbeBoom = errors.New("probe module boom")

type cliCase struct {
	name     string
	version  string
	args     []string
	env      map[string]string
	status   int
	stdout   string
	stderrIn string
}

func cliCases() []cliCase {
	dir := testDataDirFlag()
	link := testLinkFlag()
	name := testNameFlag
	relLink := "--link-socket=link.sock"
	badLvl := "--log-level=verbose"
	badFmt := "--log-format=yaml"
	badHealth := "--health-address=nope"
	tooLongLink := testLinkFlag() + strings.Repeat("a", 120)

	return []cliCase{
		{"explicit version", "v1.2.3", []string{"--version"}, nil, 0, "v1.2.3\n", ""},
		{"default version", "", []string{"--version"}, nil, 0, "dev\n", ""},
		{"unknown flag", "", []string{"--bad"}, nil, 1, "", "error: usage: unknown flag: --bad"},
		{"missing data dir", "", []string{link, name}, nil, 1, "", "AFAKT_NEXT_STORAGE_ASSETS"},
		{"relative data dir", "", []string{"--data-dir=rel", link, name}, nil, 1, "", "absolute"},
		{"missing link socket", "", []string{dir, name}, nil, 1, "", "AFAKT_NEXT_LINK_SOCKET"},
		{"relative link socket", "", []string{dir, relLink, name}, nil, 1, "", "absolute"},
		{"too long link socket", "", []string{dir, tooLongLink, name}, nil, 1, "", "link-socket"},
		{"missing worker name", "", []string{dir, link}, nil, 1, "", "AFAKT_NEXT_WORKER_NAME"},
		{"invalid worker name", "", []string{dir, link, "--name=Bad_Name"}, nil, 1, "", "name"},
		{
			"relative vm image",
			"",
			[]string{dir, link, name, "--vm-image=next.tar"},
			nil,
			1,
			"",
			"AFAKT_NEXT_VM_IMAGE",
		},
		{"bad log level", "", []string{dir, link, name, badLvl}, nil, 1, "", "level"},
		{"bad log format", "", []string{dir, link, name, badFmt}, nil, 1, "", "format"},
		{"bad health addr", "", []string{dir, link, name, badHealth}, nil, 1, "", "health"},
	}
}

func envLookup(values map[string]string) func(string) (string, bool) {
	return func(key string) (string, bool) {
		val, ok := values[key]

		return val, ok
	}
}

func newTestProcess(
	args []string, env map[string]string, stdout, stderr io.Writer, version string,
) cli.Process {
	var proc cli.Process

	proc.Args = args
	proc.Stdout = stdout
	proc.Stderr = stderr
	proc.LookupEnv = envLookup(env)
	proc.Version = version

	return proc
}

// needsUnixPaths skips a test whose data folders and sockets are Unix paths.
func needsUnixPaths(t *testing.T) {
	t.Helper()

	if !filepath.IsAbs("/tmp") {
		t.Skip("the test's data folders and sockets are Unix paths")
	}
}

// needsPeer skips a test that needs the worker to connect to a link socket.
func needsPeer(t *testing.T) {
	t.Helper()

	_, err := sockets.Peer(0)
	if errors.Is(err, errors.ErrUnsupported) {
		t.Skip("a worker here can't check who's behind the link socket yet")
	}
}

// needsUnelevated skips a test that runs the whole worker with this process's token.
func needsUnelevated(t *testing.T) {
	t.Helper()

	if process.Self().IsElevated() {
		t.Skip("this process is elevated, and the worker refuses that")
	}
}

func TestCLI(t *testing.T) {
	t.Parallel()
	needsUnixPaths(t)

	for _, test := range cliCases() {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			var stdout, stderr bytes.Buffer

			proc := newTestProcess(test.args, test.env, &stdout, &stderr, test.version)

			got := run(t.Context(), proc, defaultModules())
			if got != test.status {
				t.Errorf("status = %d, want %d (stderr=%q)", got, test.status, stderr.String())
			}

			if stdout.String() != test.stdout {
				t.Errorf("stdout = %q, want %q", stdout.String(), test.stdout)
			}

			if test.stderrIn != "" && !strings.Contains(stderr.String(), test.stderrIn) {
				t.Errorf("stderr = %q, want substring %q", stderr.String(), test.stderrIn)
			}

			if test.stderrIn == "" && stderr.Len() != 0 {
				t.Errorf("stderr = %q, want empty", stderr.String())
			}
		})
	}
}

// loadNamed loads a worker's configuration from env, a name flag, and more flags.
func loadNamed(t *testing.T, env map[string]string, more ...string) workerConfig {
	t.Helper()

	var stdout, stderr bytes.Buffer

	args := append([]string{"--name=flag-worker"}, more...)

	cfg, showVersion, err := load(newTestProcess(args, env, &stdout, &stderr, "test"))
	if err != nil || showVersion {
		t.Fatalf("load(%q) = (%+v, %v, %v)", args, cfg, showVersion, err)
	}

	return cfg
}

func TestConfigPrecedence(t *testing.T) {
	t.Parallel()
	needsUnixPaths(t)

	env := map[string]string{
		dataDirEnv:       envDir(),
		linkSocketEnv:    envLink(),
		workerNameEnv:    "env-worker",
		vmImageEnv:       envImage(),
		healthAddressEnv: envHealth,
		logLevelEnv:      "debug",
		logFormatEnv:     envFormat,
	}

	cfg := loadNamed(t, env)

	if cfg.dataDir != envDir() || cfg.linkSocket != envLink() {
		t.Errorf("paths = (%q, %q)", cfg.dataDir, cfg.linkSocket)
	}

	if cfg.name != "flag-worker" {
		t.Errorf("name = %q, want flag-worker", cfg.name)
	}

	if cfg.vmImage != envImage() {
		t.Errorf("vmImage = %q, want %q", cfg.vmImage, envImage())
	}

	if cfg.healthAddress != envHealth || cfg.logFormat != envFormat {
		t.Errorf("health/format = (%q, %q)", cfg.healthAddress, cfg.logFormat)
	}
}

// Safety: a variable of the other afakt-worker, without NEXT, changes no setting.
func TestIgnoresNamesWithoutNext(t *testing.T) {
	t.Parallel()
	needsUnixPaths(t)

	old := map[string]string{
		"AFAKT_STORAGE_ASSETS": envDir(),
		"AFAKT_LINK_SOCKET":    envLink(),
		"AFAKT_WORKER_NAME":    "env-worker",
		"AFAKT_VM_IMAGE":       envImage(),
		"AFAKT_HEALTH_ADDRESS": envHealth,
		"AFAKT_LOG_LEVEL":      "debug",
		"AFAKT_LOG_FORMAT":     envFormat,
	}

	cfg := loadNamed(t, old, testDataDirFlag(), testLinkFlag())
	if cfg.vmImage != "" || cfg.healthAddress != defaultHealthAddress ||
		cfg.logLevel != slog.LevelInfo || cfg.logFormat != defaultLogFormat {
		t.Errorf("an old name changed an optional setting: %+v", cfg)
	}

	// Each of the three required settings, with the other two as flags.
	required := []string{testDataDirFlag(), testLinkFlag(), testNameFlag}
	for i, flag := range required {
		var stdout, stderr bytes.Buffer

		args := slices.Concat(required[:i], required[i+1:])

		_, _, err := load(newTestProcess(args, old, &stdout, &stderr, "test"))
		if err == nil {
			t.Errorf("an old name stood in for %s", flag)
		}
	}
}

// Safety: the flag for the VM image wins over the environment, also when it's empty.
func TestVMImageFlag(t *testing.T) {
	t.Parallel()
	needsUnixPaths(t)

	env := map[string]string{
		dataDirEnv:    envDir(),
		linkSocketEnv: envLink(),
		vmImageEnv:    envImage(),
	}

	for _, test := range []struct{ flag, want string }{
		{"--vm-image=" + absolute("/tmp/flag-vm.tar"), absolute("/tmp/flag-vm.tar")},
		{"--vm-image=", ""},
	} {
		if cfg := loadNamed(t, env, test.flag); cfg.vmImage != test.want {
			t.Errorf("%s: vmImage = %q, want %q", test.flag, cfg.vmImage, test.want)
		}
	}
}

type stubLinkServer struct {
	socket   string
	listener net.Listener
	server   *http.Server
	done     chan struct{}
}

func startStubLinkServer(t *testing.T, socket string) *stubLinkServer {
	t.Helper()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /ping", func(writer http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(writer, "pong")
	})

	var lc net.ListenConfig

	listener, err := lc.Listen(t.Context(), "unix", socket)
	if err != nil {
		t.Fatalf("listen %s: %v", socket, err)
	}

	srv := new(http.Server)
	srv.Handler = mux
	srv.ReadHeaderTimeout = 5 * time.Second
	done := make(chan struct{})

	go func() {
		defer close(done)

		_ = srv.Serve(listener)
	}()

	stub := &stubLinkServer{
		socket:   socket,
		listener: listener,
		server:   srv,
		done:     done,
	}
	t.Cleanup(stub.stop)

	return stub
}

func (s *stubLinkServer) stop() {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	_ = s.server.Shutdown(ctx)
	_ = s.listener.Close()
	<-s.done
}

func startWorker(
	ctx context.Context,
	t *testing.T,
	dataDir, linkSocket, name string,
	mods moduleSet,
) (string, <-chan int) {
	t.Helper()

	reader, writer := io.Pipe()
	done := make(chan int, 1)

	go func() {
		defer func() { _ = writer.Close() }()

		args := []string{
			"--data-dir=" + dataDir,
			"--link-socket=" + linkSocket,
			"--name=" + name,
			testHealthFlag,
		}
		done <- run(ctx, newTestProcess(args, nil, io.Discard, writer, "test"), mods)
	}()

	return awaitHealthAddress(t, reader), done
}

func awaitHealthAddress(t *testing.T, reader io.Reader) string {
	t.Helper()

	scanner := bufio.NewScanner(reader)
	for scanner.Scan() {
		var entry struct {
			Listener string `json:"listener"`
			Msg      string `json:"msg"`
			Address  string `json:"address"`
		}

		err := json.Unmarshal(scanner.Bytes(), &entry)
		if err != nil {
			continue
		}

		if entry.Listener == "health" && entry.Msg == "listening" && entry.Address != "" {
			// Drain remaining logs so the pipe writer never blocks.
			go func() { _, _ = io.Copy(io.Discard, reader) }()

			return entry.Address
		}
	}

	t.Fatalf("health listener did not start: %v", scanner.Err())

	return ""
}

func doGet(ctx context.Context, client *http.Client, url string) (int, string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return 0, "", fmt.Errorf("create request: %w", err)
	}

	resp, err := client.Do(req)
	if err != nil {
		return 0, "", fmt.Errorf("send request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return 0, "", fmt.Errorf("read response: %w", err)
	}

	return resp.StatusCode, string(body), nil
}

func waitReady(
	t *testing.T, client *http.Client, healthAddr string, wantStatus int,
) map[string]bool {
	t.Helper()

	deadline := time.Now().Add(8 * time.Second)
	url := "http://" + healthAddr + "/readyz"

	for {
		status, body, err := doGet(t.Context(), client, url)
		if err == nil && status == wantStatus {
			var checks map[string]bool

			if json.Unmarshal([]byte(body), &checks) == nil {
				return checks
			}
		}

		if time.Now().After(deadline) {
			t.Fatalf("GET /readyz did not reach %d (last status=%d body=%q err=%v)",
				wantStatus, status, body, err)
		}

		time.Sleep(50 * time.Millisecond)
	}
}

// runSecondWorker starts another worker, which has to stop with one of the errors wanted.
func runSecondWorker(t *testing.T, dataDir, linkSocket string, wanted ...string) {
	t.Helper()

	var stderr bytes.Buffer

	args := []string{
		"--data-dir=" + dataDir,
		"--link-socket=" + linkSocket,
		testWorker2Flag,
		testHealthFlag,
	}
	status := run(
		t.Context(), newTestProcess(args, nil, io.Discard, &stderr, "test"),
		defaultModules(),
	)

	found := slices.ContainsFunc(wanted, func(want string) bool {
		return strings.Contains(stderr.String(), want)
	})
	if status == 0 || !found {
		t.Fatalf("second worker (%s): status=%d stderr=%q, want one of %q",
			dataDir, status, stderr.String(), wanted)
	}
}

func assertDuplicateWorkersRefused(t *testing.T, dataDir, linkSocket string) {
	t.Helper()

	const wantLocked = "another afakt worker uses the folder"

	runSecondWorker(t, dataDir, linkSocket, wantLocked)

	symlinkDir := filepath.Join(t.TempDir(), "link-dir")

	err := os.Symlink(dataDir, symlinkDir)
	if err != nil {
		// Windows lets only some accounts make links. CI's account is one.
		t.Logf("no links here, so no worker on one is tried: %v", err)

		return
	}

	// Linux and macOS refuse a linked data folder, and follow a linked parent to the lock.
	// Windows follows a link only for some sessions, and refuses the folder otherwise.
	linked, parent := []string{"not a directory"}, []string{wantLocked}
	if folderstest.ListDecides {
		linked = []string{wantLocked, "prepare worker data folder"}
		parent = linked
	}

	runSecondWorker(t, symlinkDir, linkSocket, linked...)

	// Symlinked parent pointing to the same folder is refused by the lock.
	symlinkParent := filepath.Join(t.TempDir(), "parent-link")

	err = os.Symlink(filepath.Dir(dataDir), symlinkParent)
	if err != nil {
		t.Fatal(err)
	}

	runSecondWorker(t, filepath.Join(symlinkParent, filepath.Base(dataDir)), linkSocket, parent...)
}

func newLifecycleModule(t *testing.T, saveLink func(sdk.Config)) moduleSet {
	t.Helper()

	return moduleSet{
		register: func(_ context.Context, deps moduleDeps) ([]runnerFunc, error) {
			if deps.name != testWorkerName {
				t.Errorf("moduleDeps.name = %q, want worker-1", deps.name)
			}

			if deps.vmImage != "" {
				t.Errorf("moduleDeps.vmImage = %q, want empty", deps.vmImage)
			}

			saveLink(deps.link)
			deps.health.Ready("probe", func(context.Context) bool { return true })

			return []runnerFunc{func(ctx context.Context) error {
				<-ctx.Done()

				return nil
			}}, nil
		},
	}
}

func assertLinkAnswers(t *testing.T, link sdk.Config) {
	t.Helper()

	client, err := sdk.New(link)
	if err != nil {
		t.Fatal(err)

		return
	}

	url := client.URL() + "/ping"

	request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, url, nil)
	if err != nil {
		t.Fatal(err)

		return
	}

	answer, err := client.Do(request)
	if err != nil {
		t.Fatalf("GET /ping over the link: %v", err)

		return
	}

	defer func() { _ = answer.Body.Close() }()

	body, err := io.ReadAll(answer.Body)
	if err != nil || answer.StatusCode != http.StatusOK || string(body) != "pong" {
		t.Fatalf("GET /ping = %d %q err=%v, want 200 pong", answer.StatusCode, body, err)
	}
}

func assertServerTransitions(
	t *testing.T, httpClient *http.Client, link sdk.Config, healthAddr, dataDir, linkSocket string,
) {
	t.Helper()

	// Server appears -> worker becomes ready and the modules' link reaches it.
	stub1 := startStubLinkServer(t, linkSocket)
	checks := waitReady(t, httpClient, healthAddr, http.StatusOK)

	if !checks[serverLinkCheckName] || !checks["probe"] {
		t.Errorf("expected both checks true, got %v", checks)
	}

	assertLinkAnswers(t, link)

	assertDuplicateWorkersRefused(t, dataDir, linkSocket)

	// Server goes away -> worker becomes not ready.
	stub1.stop()

	checks = waitReady(t, httpClient, healthAddr, http.StatusServiceUnavailable)
	if checks[serverLinkCheckName] {
		t.Errorf("expected %s=false after server stops, got %v", serverLinkCheckName, checks)
	}

	// Server comes back -> worker becomes ready again. (t.Cleanup stops stub2.)
	_ = startStubLinkServer(t, linkSocket)

	checks = waitReady(t, httpClient, healthAddr, http.StatusOK)
	if !checks[serverLinkCheckName] {
		t.Errorf("expected %s=true after server returns, got %v", serverLinkCheckName, checks)
	}
}

func TestWorkerLifecycle(t *testing.T) {
	t.Parallel()
	needsPeer(t)

	dataDir := filepath.Join(folderstest.ShortAbsolute(t), "d")
	linkSocket := filepath.Join(folderstest.ShortAbsolute(t), "link.sock")

	var gotLink sdk.Config

	mods := newLifecycleModule(t, func(link sdk.Config) { gotLink = link })

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	// Start worker BEFORE the server exists.
	healthAddr, done := startWorker(ctx, t, dataDir, linkSocket, testWorkerName, mods)
	httpClient := new(http.Client)
	httpClient.Timeout = 5 * time.Second

	assertHealthy(t, httpClient, healthAddr)

	checks := waitReady(t, httpClient, healthAddr, http.StatusServiceUnavailable)
	if checks[serverLinkCheckName] {
		t.Errorf("expected %s=false before server starts, got %v", serverLinkCheckName, checks)
	}

	// Safety: the worker makes its data folder for this user alone.
	if got, want := folderstest.Rules(t, dataDir), folderstest.Private(t); got != want {
		t.Errorf("who can open the data folder: %s, want %s", got, want)
	}

	assertServerTransitions(t, httpClient, gotLink, healthAddr, dataDir, linkSocket)

	cancel()

	if code := <-done; code != 0 {
		t.Fatalf("worker exit = %d, want 0", code)
	}

	// Lock is released: a new worker can start on the same folder.
	ctx2, cancel2 := context.WithCancel(t.Context())
	defer cancel2()

	healthAddr2, done2 := startWorker(ctx2, t, dataDir, linkSocket, "worker-2", defaultModules())
	waitReady(t, httpClient, healthAddr2, http.StatusOK)
	cancel2()

	if code := <-done2; code != 0 {
		t.Fatalf("second worker after stop exit = %d, want 0", code)
	}
}

func assertHealthy(t *testing.T, client *http.Client, healthAddr string) {
	t.Helper()

	status, body, err := doGet(t.Context(), client, "http://"+healthAddr+"/healthz")
	if err != nil || status != http.StatusOK || !strings.Contains(body, `"status":"ok"`) {
		t.Fatalf("GET /healthz = %d %q err=%v", status, body, err)
	}
}

func assertStoppingHealth(t *testing.T, client *http.Client, healthAddr string) {
	t.Helper()

	// Readiness must already be off while /healthz still answers and the module drains.
	status, _, err := doGet(t.Context(), client, "http://"+healthAddr+"/readyz")
	if err != nil || status != http.StatusServiceUnavailable {
		t.Fatalf("GET /readyz during stop = %d err=%v, want 503", status, err)
	}

	status, _, err = doGet(t.Context(), client, "http://"+healthAddr+"/healthz")
	if err != nil || status != http.StatusOK {
		t.Fatalf("GET /healthz during stop = %d err=%v, want 200", status, err)
	}
}

func newShutdownModule(
	modCanceled chan struct{}, releaseMod <-chan struct{}, record func(string),
) moduleSet {
	return moduleSet{
		register: func(_ context.Context, deps moduleDeps) ([]runnerFunc, error) {
			deps.health.Ready("probe", func(context.Context) bool { return true })

			return []runnerFunc{func(ctx context.Context) error {
				<-ctx.Done()
				record("module-canceled")
				close(modCanceled)

				<-releaseMod
				record("module-stopped")

				return nil
			}}, nil
		},
	}
}

func TestShutdownOrder(t *testing.T) {
	t.Parallel()
	needsPeer(t)

	dataDir := t.TempDir()
	linkSocket := filepath.Join(folderstest.ShortAbsolute(t), "link.sock")
	stub := startStubLinkServer(t, linkSocket)

	defer stub.stop()

	var (
		lock  sync.Mutex
		order []string
	)

	record := func(event string) {
		lock.Lock()

		order = append(order, event)

		lock.Unlock()
	}

	modCanceled := make(chan struct{})
	releaseMod := make(chan struct{})
	mods := newShutdownModule(modCanceled, releaseMod, record)

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	healthAddr, done := startWorker(ctx, t, dataDir, linkSocket, testWorkerName, mods)
	httpClient := new(http.Client)
	httpClient.Timeout = 5 * time.Second

	waitReady(t, httpClient, healthAddr, http.StatusOK)

	cancel()
	<-modCanceled
	assertStoppingHealth(t, httpClient, healthAddr)
	record("readiness-off-verified")
	close(releaseMod)

	if code := <-done; code != 0 {
		t.Fatalf("worker exit = %d, want 0", code)
	}

	_, _, err := doGet(t.Context(), httpClient, "http://"+healthAddr+"/healthz")
	if err == nil {
		t.Error("expected health listener to be closed after shutdown")
	}

	lock.Lock()
	got := slices.Clone(order)
	lock.Unlock()

	want := []string{"module-canceled", "readiness-off-verified", "module-stopped"}
	if !slices.Equal(got, want) {
		t.Errorf("shutdown order = %v, want %v", got, want)
	}
}

func TestModuleErrorStopsWorker(t *testing.T) {
	t.Parallel()
	needsUnelevated(t)

	dataDir := t.TempDir()
	linkSocket := filepath.Join(folderstest.ShortAbsolute(t), "link.sock")
	stub := startStubLinkServer(t, linkSocket)

	defer stub.stop()

	otherStopped := make(chan struct{})

	mods := moduleSet{
		register: func(_ context.Context, _ moduleDeps) ([]runnerFunc, error) {
			return []runnerFunc{
				func(context.Context) error {
					return errProbeBoom
				},
				func(ctx context.Context) error {
					<-ctx.Done()
					close(otherStopped)

					return nil
				},
			}, nil
		},
	}

	var stderr bytes.Buffer

	args := []string{
		"--data-dir=" + dataDir,
		"--link-socket=" + linkSocket,
		"--name=worker-1",
		testHealthFlag,
	}

	code := run(t.Context(), newTestProcess(args, nil, io.Discard, &stderr, "test"), mods)
	if code == 0 {
		t.Fatalf("expected nonzero exit code, got 0 (stderr=%q)", stderr.String())
	}

	if !strings.Contains(stderr.String(), errProbeBoom.Error()) {
		t.Errorf("stderr = %q, want %q", stderr.String(), errProbeBoom.Error())
	}

	select {
	case <-otherStopped:
	default:
		t.Error("other module was not stopped when sibling returned an error")
	}
}

func TestModuleStopTimeout(t *testing.T) {
	t.Parallel()

	dataDir := t.TempDir()
	linkSocket := filepath.Join(folderstest.ShortAbsolute(t), "link.sock")

	release := make(chan struct{})
	defer close(release)

	mods := moduleSet{
		register: func(_ context.Context, _ moduleDeps) ([]runnerFunc, error) {
			return []runnerFunc{func(context.Context) error {
				<-release

				return nil
			}}, nil
		},
	}

	cfg := workerConfig{
		dataDir:       dataDir,
		linkSocket:    linkSocket,
		name:          testWorkerName,
		vmImage:       "",
		healthAddress: "127.0.0.1:0",
		logLevel:      0,
		logFormat:     "json",
	}

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	var logBuf bytes.Buffer

	log := newLogger(&logBuf, 0, "json")
	opts := runtimeOptions{
		token: fakeToken(false),
		probe: probeTiming{
			initialBackoff: 20 * time.Millisecond,
			maxBackoff:     50 * time.Millisecond,
			interval:       20 * time.Millisecond,
		},
		stopLimit: 50 * time.Millisecond,
	}

	done := make(chan error, 1)

	go func() {
		done <- serve(ctx, log, cfg, "test", emptyEnv, mods, opts)
	}()

	time.Sleep(50 * time.Millisecond)
	cancel()

	err := <-done
	if !errors.Is(err, errModuleStopTimeout) {
		t.Fatalf("serve() err = %v, want %v", err, errModuleStopTimeout)
	}
}

type fakeToken bool

func (f fakeToken) IsElevated() bool { return bool(f) }

// Safety: with an administrator's rights, the worker makes no folder and starts no
// module, so nothing inherits the rights. AFAKT_ALLOW_ELEVATED doesn't change that.
func TestElevatedRefused(t *testing.T) {
	t.Parallel()

	var cfg workerConfig

	cfg.dataDir = filepath.Join(t.TempDir(), "worker")

	opts := defaultRuntimeOptions()
	opts.token = fakeToken(true)

	var mods moduleSet

	mods.register = func(context.Context, moduleDeps) ([]runnerFunc, error) {
		t.Error("a module was built")

		return nil, nil
	}
	allowed := func(string) (string, bool) { return "1", true }
	log := slog.New(slog.DiscardHandler)

	err := serve(t.Context(), log, cfg, "test", allowed, mods, opts)
	if !errors.Is(err, process.ErrElevated) ||
		!strings.Contains(err.Error(), "shell that isn't elevated") {
		t.Errorf("serve() = %v; want %v and what to do", err, process.ErrElevated)
	}

	_, err = os.Lstat(cfg.dataDir)
	if !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the data folder: %v; want none", err)
	}
}

func TestBuildPassesVMImage(t *testing.T) {
	t.Parallel()

	vmPath := absolute("/tmp/local-vm.tar")

	var got string

	cfg := workerConfig{
		dataDir:       absolute("/tmp/afw"),
		linkSocket:    absolute("/tmp/afw/link.sock"),
		name:          testWorkerName,
		vmImage:       vmPath,
		healthAddress: "127.0.0.1:0",
		logLevel:      0,
		logFormat:     "json",
	}

	mods := moduleSet{
		register: func(_ context.Context, deps moduleDeps) ([]runnerFunc, error) {
			got = deps.vmImage

			return nil, nil
		},
	}

	var conn connections

	conn.link = newLinkConn(cfg.linkSocket, defaultProbeTiming())

	_, err := build(t.Context(), cfg, "test", newLogger(io.Discard, 0, "json"), conn, mods)
	if err != nil {
		t.Fatalf("build() err = %v", err)
	}

	if got != vmPath {
		t.Fatalf("moduleDeps.vmImage = %q, want %q", got, vmPath)
	}
}

func emptyEnv(string) (string, bool) { return "", false }

func TestLinkClientRefusesNonSocketAndSymlink(t *testing.T) {
	t.Parallel()
	needsPeer(t)

	dir := folderstest.ShortAbsolute(t)
	regularFile := filepath.Join(dir, "not-a-socket")

	err := os.WriteFile(regularFile, []byte("x"), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	link := newLinkConn(regularFile, defaultProbeTiming())

	err = link.probe(t.Context())
	if !errors.Is(err, errLinkNotSocket) {
		t.Errorf("regular file probe = %v, want %v", err, errLinkNotSocket)
	}

	realSocket := filepath.Join(dir, "real.sock")
	stub := startStubLinkServer(t, realSocket)

	defer stub.stop()

	symSocket := filepath.Join(dir, "sym.sock")

	err = os.Symlink(realSocket, symSocket)
	if err != nil {
		// Windows lets only some accounts make links. CI's account is one.
		t.Logf("no links here, so no link to a socket is tried: %v", err)

		return
	}

	symLink := newLinkConn(symSocket, defaultProbeTiming())

	err = symLink.probe(t.Context())
	if !errors.Is(err, errLinkNotSocket) {
		t.Errorf("symlink probe = %v, want %v", err, errLinkNotSocket)
	}
}
