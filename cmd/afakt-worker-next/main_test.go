// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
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

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/workloadstest"
	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/folders/folderstest"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/process"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/sockets"
	sdk "go.tbhb.dev/afakt/sdk/go"
	"go.tbhb.dev/afakt/sdk/go/admin"
)

const testHealthFlag = "--health-address=127.0.0.1:0"

// The made-up settings that the tests put into the environment. Each path goes
// through absolute.
const (
	envDir   = "/tmp/env-dir"
	envLink  = "/tmp/env-dir/link.sock"
	envImage = "/tmp/env-vm.tar"
	envSet   = "true"

	envHealth = "127.0.0.1:9001"
	envFormat = "text"
)

// absolute makes a path that's absolute on Linux and macOS absolute on Windows too,
// which wants a drive.
func absolute(path string) string {
	return filepath.VolumeName(os.TempDir()) + filepath.FromSlash(path)
}

func testDataDirFlag() string { return "--data-dir=" + absolute("/tmp/afw") }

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
	link := "--link-socket=" + absolute("/tmp/afw/link.sock")
	relLink := "--link-socket=link.sock"
	badLvl := "--log-level=verbose"
	badFmt := "--log-format=yaml"
	badHealth := "--health-address=nope"
	tooLongLink := "--link-socket=" + absolute("/tmp/"+strings.Repeat("a", 120)+"/link.sock")
	tooLongDir := "--data-dir=" + absolute("/tmp/"+strings.Repeat("a", 120))

	return []cliCase{
		{"explicit version", "v1.2.3", []string{"--version"}, nil, 0, "v1.2.3\n", ""},
		{"default version", "", []string{"--version"}, nil, 0, "dev\n", ""},
		{"unknown flag", "", []string{"--bad"}, nil, 1, "", "error: usage: unknown flag: --bad"},
		{"no name anymore", "", []string{dir, "--name=w"}, nil, 1, "", "unknown flag: --name"},
		{"missing data dir", "", []string{link}, nil, 1, "", "AFAKT_NEXT_STORAGE_ASSETS"},
		{"relative data dir", "", []string{"--data-dir=rel"}, nil, 1, "", "absolute"},
		{"too long data dir", "", []string{tooLongDir}, nil, 1, "", "--data-dir"},
		{"relative link socket", "", []string{dir, relLink}, nil, 1, "", "absolute"},
		{"too long link socket", "", []string{dir, tooLongLink}, nil, 1, "", "link-socket"},
		{
			"relative vm image", "",
			[]string{dir, "--vm-image=next.tar"},
			nil,
			1, "", "AFAKT_NEXT_VM_IMAGE",
		},
		{
			"bad key in file", "",
			[]string{dir},
			map[string]string{keyInFileEnv: "maybe"},
			1, "", "AFAKT_NEXT_WORKER_KEY_IN_FILE",
		},
		{"bad log level", "", []string{dir, badLvl}, nil, 1, "", "level"},
		{"bad log format", "", []string{dir, badFmt}, nil, 1, "", "format"},
		{"bad health addr", "", []string{dir, badHealth}, nil, 1, "", "health"},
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

func TestCLI(t *testing.T) {
	t.Parallel()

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

// loaded loads a worker's configuration from env and flags.
func loaded(t *testing.T, env map[string]string, args ...string) workerConfig {
	t.Helper()

	var stdout, stderr bytes.Buffer

	cfg, showVersion, err := load(newTestProcess(args, env, &stdout, &stderr, "test"))
	if err != nil || showVersion {
		t.Fatalf("load(%q) = (%+v, %v, %v)", args, cfg, showVersion, err)
	}

	return cfg
}

func TestConfigPrecedence(t *testing.T) {
	t.Parallel()

	env := map[string]string{
		dataDirEnv:       absolute(envDir),
		linkSocketEnv:    absolute(envLink),
		keyInFileEnv:     envSet,
		vmImageEnv:       absolute(envImage),
		healthAddressEnv: envHealth,
		logLevelEnv:      "debug",
		logFormatEnv:     envFormat,
	}

	cfg := loaded(t, env)

	if cfg.dataDir != absolute(envDir) || cfg.linkSocket != absolute(envLink) || !cfg.keyInFile {
		t.Errorf("got %+v", cfg)
	}

	if cfg.vmImage != absolute(envImage) {
		t.Errorf("vmImage = %q, want %q", cfg.vmImage, absolute(envImage))
	}

	if cfg.healthAddress != envHealth || cfg.logFormat != envFormat {
		t.Errorf("health/format = (%q, %q)", cfg.healthAddress, cfg.logFormat)
	}
}

// The key file and the link socket are off without a setting, and the flag for the
// key file wins over its variable.
func TestOptionalSettings(t *testing.T) {
	t.Parallel()

	env := map[string]string{dataDirEnv: absolute(envDir), keyInFileEnv: envSet}
	if loaded(t, env, "--key-in-file=false").keyInFile {
		t.Error("the flag didn't win over the variable")
	}

	alone := loaded(t, nil, testDataDirFlag())
	if alone.linkSocket != "" || alone.keyInFile {
		t.Errorf("without them, got %+v", alone)
	}

	if !loaded(t, nil, testDataDirFlag(), "--key-in-file").keyInFile {
		t.Error("--key-in-file set nothing")
	}
}

// Safety: a variable of the other afakt-worker, without NEXT, changes no setting.
func TestIgnoresNamesWithoutNext(t *testing.T) {
	t.Parallel()

	old := map[string]string{
		"AFAKT_STORAGE_ASSETS":     absolute(envDir),
		"AFAKT_LINK_SOCKET":        absolute(envLink),
		"AFAKT_WORKER_KEY_IN_FILE": envSet,
		"AFAKT_VM_IMAGE":           absolute(envImage),
		"AFAKT_HEALTH_ADDRESS":     envHealth,
		"AFAKT_LOG_LEVEL":          "debug",
		"AFAKT_LOG_FORMAT":         envFormat,
	}

	cfg := loaded(t, old, testDataDirFlag())
	if cfg.linkSocket != "" || cfg.keyInFile || cfg.vmImage != "" ||
		cfg.healthAddress != defaultHealthAddress || cfg.logLevel != slog.LevelInfo ||
		cfg.logFormat != defaultLogFormat {
		t.Errorf("an old name changed an optional setting: %+v", cfg)
	}

	var stdout, stderr bytes.Buffer

	_, _, err := load(newTestProcess(nil, old, &stdout, &stderr, "test"))
	if err == nil {
		t.Error("an old name stood in for --data-dir")
	}
}

// Safety: the flag for the VM image wins over the environment, also when it's empty.
func TestVMImageFlag(t *testing.T) {
	t.Parallel()

	env := map[string]string{dataDirEnv: absolute(envDir), vmImageEnv: absolute(envImage)}
	flagImage := absolute("/tmp/flag-vm.tar")

	for _, test := range []struct{ flag, want string }{
		{"--vm-image=" + flagImage, flagImage},
		{"--vm-image=", ""},
	} {
		if cfg := loaded(t, env, test.flag); cfg.vmImage != test.want {
			t.Errorf("%s: vmImage = %q, want %q", test.flag, cfg.vmImage, test.want)
		}
	}
}

// logged is what a worker has written to its log.
type logged struct {
	mutex sync.Mutex
	text  bytes.Buffer
}

func (l *logged) Write(data []byte) (int, error) {
	l.mutex.Lock()
	defer l.mutex.Unlock()

	_, _ = l.text.Write(data) // A buffer takes every write.

	return len(data), nil
}

func (l *logged) String() string {
	l.mutex.Lock()
	defer l.mutex.Unlock()

	return l.text.String()
}

type fakeToken bool

func (f fakeToken) IsElevated() bool { return bool(f) }

// unelevated is the program's options with a token that isn't elevated. CI's Windows
// job runs with an administrator's rights, which the worker refuses.
func unelevated() runtimeOptions {
	opts := defaultRuntimeOptions()
	opts.token = fakeToken(false)

	return opts
}

func startWorker(
	ctx context.Context, t *testing.T, log *logged, mods moduleSet, args ...string,
) (string, <-chan int) {
	t.Helper()

	all := append([]string{testHealthFlag}, args...)
	done := make(chan int, 1)

	go func() {
		done <- runWith(ctx, newTestProcess(all, nil, io.Discard, log, "test"), mods, unelevated())
	}()

	return awaitHealthAddress(t, log, done), done
}

func awaitHealthAddress(t *testing.T, log *logged, done <-chan int) string {
	t.Helper()

	for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline); {
		for line := range strings.Lines(log.String()) {
			var entry struct {
				Listener string `json:"listener"`
				Msg      string `json:"msg"`
				Address  string `json:"address"`
			}

			err := json.Unmarshal([]byte(line), &entry)
			if err == nil && entry.Listener == "health" && entry.Msg == "listening" {
				return entry.Address
			}
		}

		select {
		case code := <-done:
			t.Fatalf("the worker ended with %d: %s", code, log)
		case <-time.After(20 * time.Millisecond):
		}
	}

	t.Fatalf("health listener did not start: %s", log)

	return ""
}

// awaitLogged waits until the log of a running worker has line.
func awaitLogged(t *testing.T, log *logged, done <-chan int, line string) {
	t.Helper()

	for deadline := time.Now().Add(20 * time.Second); !strings.Contains(log.String(), line); {
		if time.Now().After(deadline) {
			t.Fatalf("the log never had %q: %s", line, log)
		}

		select {
		case code := <-done:
			t.Fatalf("the worker ended with %d: %s", code, log)
		case <-time.After(20 * time.Millisecond):
		}
	}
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
func runSecondWorker(t *testing.T, dataDir string, wanted ...string) {
	t.Helper()

	var stderr bytes.Buffer

	args := []string{"--data-dir=" + dataDir, testHealthFlag}
	status := runWith(
		t.Context(), newTestProcess(args, nil, io.Discard, &stderr, "test"), defaultModules(),
		unelevated(),
	)

	found := slices.ContainsFunc(wanted, func(want string) bool {
		return strings.Contains(stderr.String(), want)
	})
	if status == 0 || !found {
		t.Fatalf("second worker (%s): status=%d stderr=%q, want one of %q",
			dataDir, status, stderr.String(), wanted)
	}
}

// joinedServer asks the worker's own API for its server.
func joinedServer(t *testing.T, dataDir string) *admin.WorkerServer {
	t.Helper()

	transport, err := sdk.New(sdk.Config{
		Address: "", Socket: filepath.Join(dataDir, workloads.WorkerSocket),
		CheckPeer: func(conn *net.UnixConn) error { return sockets.CheckPeer(conn) },
		Timeout:   10 * time.Second, MaxAnswer: 0,
	})
	if err != nil || transport == nil {
		t.Fatal(err)

		return nil
	}

	client, err := admin.NewClientWithResponses(transport.URL(), admin.WithHTTPClient(transport))
	if err != nil || client == nil {
		t.Fatal(err)

		return nil
	}

	answer, err := client.GetWorkerServerWithResponse(t.Context())
	if err != nil || answer == nil || answer.JSON200 == nil {
		t.Fatalf("the worker's own API: %v", err)

		return nil
	}

	return answer.JSON200.Server
}

// A worker starts, stops and starts again without a server, says once that it waits
// for one, answers on its own socket, and is alive and not ready.
func TestWorkerWithoutServer(t *testing.T) {
	t.Parallel()

	dataDir := workloadstest.Folder(t)
	httpClient := new(http.Client)
	httpClient.Timeout = 5 * time.Second

	for start := range 2 {
		runWithoutServer(t, httpClient, dataDir, start == 0)
	}
}

// runWithoutServer starts a worker that has no server, looks at it, and stops it.
func runWithoutServer(t *testing.T, httpClient *http.Client, dataDir string, first bool) {
	t.Helper()

	log := new(logged)

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	healthAddr, done := startWorker(ctx, t, log, defaultModules(), "--data-dir="+dataDir)

	assertHealthy(t, httpClient, healthAddr)

	checks := waitReady(t, httpClient, healthAddr, http.StatusServiceUnavailable)
	if checks[serverCheckName] {
		t.Errorf("a worker without a server is ready: %v", checks)
	}

	if server := joinedServer(t, dataDir); server != nil {
		t.Errorf("a new worker has the server %+v", server)
	}

	if first {
		checkOwnFolder(t, dataDir)
	}

	const waits = "the worker has no server, and waits for afakt worker join"

	// A busy machine takes seconds to get there.
	awaitLogged(t, log, done, waits)

	// Long enough for two looks at a server, if there were one.
	time.Sleep(time.Second)
	cancel()

	if code := <-done; code != 0 {
		t.Fatalf("worker exit = %d: %s", code, log)
	}

	text := log.String()
	if strings.Count(text, waits) != 1 || strings.Contains(text, `"level":"WARN"`) ||
		strings.Contains(text, `"level":"ERROR"`) {
		t.Errorf("the log: %s", text)
	}
}

// checkOwnFolder wants the data folder private, and no second worker in it,
// directly or through a symbolic link.
func checkOwnFolder(t *testing.T, dataDir string) {
	t.Helper()

	if got, want := folderstest.Rules(t, dataDir), folderstest.Private(t); got != want {
		t.Errorf("the data folder lets in %s, and a private folder %s", got, want)
	}

	const wantLocked = "another afakt worker uses the folder"

	runSecondWorker(t, dataDir, wantLocked)

	linkRoot := filepath.Dir(workloadstest.Folder(t))
	symlinkDir := filepath.Join(linkRoot, "l")

	err := os.Symlink(dataDir, symlinkDir)
	if err != nil {
		if !folderstest.ListDecides {
			t.Fatalf("symlink data folder: %v", err)
		}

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

	runSecondWorker(t, symlinkDir, linked...)

	symlinkParent := filepath.Join(linkRoot, "p")

	err = os.Symlink(filepath.Dir(dataDir), symlinkParent)
	if err != nil {
		t.Fatal(err)
	}

	runSecondWorker(t, filepath.Join(symlinkParent, filepath.Base(dataDir)), parent...)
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
		register: func(_ context.Context, deps moduleDeps) (wired, error) {
			deps.health.Ready("probe", func(context.Context) bool { return true })

			return wired{runners: []runnerFunc{func(ctx context.Context) error {
				<-ctx.Done()
				record("module-canceled")
				close(modCanceled)

				<-releaseMod
				record("module-stopped")

				return nil
			}}, worker: nil}, nil
		},
	}
}

func TestShutdownOrder(t *testing.T) {
	t.Parallel()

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

	healthAddr, done := startWorker(
		ctx,
		t,
		new(logged),
		mods,
		"--data-dir="+workloadstest.Folder(t),
	)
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

	otherStopped := make(chan struct{})

	mods := moduleSet{
		register: func(_ context.Context, _ moduleDeps) (wired, error) {
			return wired{runners: []runnerFunc{
				func(context.Context) error {
					return errProbeBoom
				},
				func(ctx context.Context) error {
					<-ctx.Done()
					close(otherStopped)

					return nil
				},
			}, worker: nil}, nil
		},
	}

	var stderr bytes.Buffer

	args := []string{"--data-dir=" + workloadstest.Folder(t), testHealthFlag}

	proc := newTestProcess(args, nil, io.Discard, &stderr, "test")

	code := runWith(t.Context(), proc, mods, unelevated())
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

// testConfig is a worker's configuration in a folder.
func testConfig(dataDir string) workerConfig {
	return workerConfig{
		dataDir:       dataDir,
		linkSocket:    "",
		vmImage:       "",
		keyInFile:     true,
		healthAddress: "127.0.0.1:0",
		logLevel:      0,
		logFormat:     "json",
	}
}

func TestModuleStopTimeout(t *testing.T) {
	t.Parallel()

	release := make(chan struct{})
	defer close(release)

	mods := moduleSet{
		register: func(_ context.Context, _ moduleDeps) (wired, error) {
			return wired{runners: []runnerFunc{func(context.Context) error {
				<-release

				return nil
			}}, worker: nil}, nil
		},
	}

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	var logBuf bytes.Buffer

	log := newLogger(&logBuf, 0, "json")
	opts := runtimeOptions{token: fakeToken(false), stopLimit: 50 * time.Millisecond}
	cfg := testConfig(workloadstest.Folder(t))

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

// Safety: with an administrator's rights, the worker makes no folder and starts no
// module, so nothing inherits the rights. AFAKT_ALLOW_ELEVATED doesn't change that.
func TestElevatedRefused(t *testing.T) {
	t.Parallel()

	var cfg workerConfig

	cfg.dataDir = filepath.Join(t.TempDir(), "worker")

	opts := defaultRuntimeOptions()
	opts.token = fakeToken(true)

	var mods moduleSet

	mods.register = func(context.Context, moduleDeps) (wired, error) {
		t.Error("a module was built")

		return wired{runners: nil, worker: nil}, nil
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

func TestBuildPassesSettings(t *testing.T) {
	t.Parallel()

	vmPath := absolute("/tmp/local-vm.tar")

	var got moduleDeps

	cfg := testConfig(absolute("/tmp/afw"))
	cfg.vmImage = vmPath

	mods := moduleSet{
		register: func(_ context.Context, deps moduleDeps) (wired, error) {
			got = deps

			return wired{runners: nil, worker: nil}, nil
		},
	}

	_, err := build(t.Context(), cfg, "test", newLogger(io.Discard, 0, "json"), mods)
	if err != nil {
		t.Fatalf("build() err = %v", err)
	}

	if got.vmImage != vmPath || !got.keyInFile || got.dataDir != cfg.dataDir || got.linkPath != "" {
		t.Fatalf("moduleDeps = %+v", got)
	}
}

func emptyEnv(string) (string, bool) { return "", false }
