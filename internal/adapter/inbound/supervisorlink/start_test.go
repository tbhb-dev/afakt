// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisorlink_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/inbound/supervisorlink"
	"go.tbhb.dev/afakt/internal/app/workers"
	"go.tbhb.dev/afakt/internal/domain/worker"
	"go.tbhb.dev/afakt/internal/support/health"
)

const key = "model_socket"

var errRefused = errors.New("refused")

// listening is a listener that fails to accept, and records its end.
type listening struct {
	net.Listener

	closed atomic.Bool
}

func (l *listening) Accept() (net.Conn, error) { return nil, errRefused }

func (*listening) Addr() net.Addr { return new(net.UnixAddr) }

func (l *listening) Close() error {
	l.closed.Store(true)

	return nil
}

// fakes are the parts that a server supplies, and what they were asked.
type fakes struct {
	supervisorlink.Options

	listened atomic.Bool
}

// newFakes returns options for a socket in a new folder, where each part succeeds.
func newFakes(t *testing.T, listener net.Listener) *fakes {
	t.Helper()

	fake := new(fakes)
	fake.Options = supervisorlink.Options{
		Stop: nil, Enabled: true, Path: filepath.Join(t.TempDir(), "link.sock"), API: "", Key: key,
		Validate: func(string) error { return nil },
		Own:      anyone,
		Listen: func(context.Context, string) (net.Listener, error) {
			fake.listened.Store(true)

			return listener, nil
		},
		Add:          func(string, string) error { return nil },
		Present:      func(context.Context, ...string) bool { return true },
		Count:        func(next http.Handler) http.Handler { return next },
		Checks:       map[string]func(context.Context) bool{},
		Repositories: nil, Outputs: nil, Inputs: nil, Reports: nil, AdmitReport: nil,
	}

	return fake
}

// lockedLog is a log that a test reads while the server writes it.
type lockedLog struct {
	mutex  sync.Mutex
	buffer bytes.Buffer
}

func (l *lockedLog) Write(p []byte) (int, error) {
	l.mutex.Lock()
	defer l.mutex.Unlock()

	n, _ := l.buffer.Write(p) // It never fails.

	return n, nil
}

func (l *lockedLog) String() string {
	l.mutex.Lock()
	defer l.mutex.Unlock()

	return l.buffer.String()
}

func quiet() (*slog.Logger, *bytes.Buffer) {
	var logs bytes.Buffer

	return slog.New(slog.NewTextHandler(&logs, nil)), &logs
}

// Disabled listeners leave the socket and readiness checks alone, and only a missing path
// is worth a warning.
func TestStartOff(t *testing.T) {
	t.Parallel()

	for path, warning := range map[string]string{
		"/run/link.sock": "", "": "no absolute path for link.sock",
	} {
		fake := newFakes(t, new(listening))
		fake.Enabled, fake.Path = false, path

		log, logs := quiet()
		requireOK(t, supervisorlink.Start(t.Context(), log, fake.Options, gateway(echo))())

		if fake.listened.Load() || len(fake.Checks) != 0 ||
			!strings.Contains(logs.String(), warning) || (logs.Len() == 0) != (warning == "") {
			t.Errorf("%q: listened %t, checks %d, log %q",
				path, fake.listened.Load(), len(fake.Checks), logs)
		}
	}
}

// A repository still downloads when the server can't answer model requests, and a model
// request gets told so.
func TestStartWithoutGateway(t *testing.T) {
	t.Setenv("TMPDIR", "/tmp")

	fake := newFakes(t, nil)
	fake.Listen = listenUnix
	fake.Repositories = repositories(func(context.Context, string) (*bundle, error) {
		return bundleOf("the bundle"), nil
	})

	log, _ := quiet()
	stop := supervisorlink.Start(t.Context(), log, fake.Options, nil)

	defer func() { requireOK(t, stop()) }()

	worker := new(link)
	worker.client = clientTo(fake.Path)

	defer worker.client.CloseIdleConnections()

	status, body := worker.ask(t, http.MethodGet)
	data, err := io.ReadAll(body)

	if err != nil || !strings.HasPrefix(status, "200 ") || string(data) != "the bundle" {
		t.Errorf("repository: %s %q, %v", status, data, err)
	}

	checkNoGateway(t, fixture{client: worker.client, stop: nil, done: nil})

	if !fake.Checks[key](t.Context()) {
		t.Error("the check isn't true without a gateway")
	}
}

// checkNoGateway expects the refusal of a model request, in the form that a harness reads.
func checkNoGateway(t *testing.T, client fixture) {
	t.Helper()

	const want = `{"type":"error","error":{"type":"api_error","message":"afakt LLM gateway: ` +
		`gateway-unavailable: this server takes no model requests"}}` + "\n"

	answer, err := client.send(t, route, "hi", nil)
	if err != nil || answer == nil {
		t.Fatal(err)

		return
	}

	body, err := io.ReadAll(answer.Body)
	if err != nil || answer.Body.Close() != nil ||
		answer.StatusCode != http.StatusServiceUnavailable || string(body) != want ||
		answer.Header.Get("Content-Type") != "application/json" ||
		answer.Header.Get("Afakt-Llm-Gateway-Error") != "gateway-unavailable" {
		t.Errorf("without a gateway: %d %v %q, %v", answer.StatusCode, answer.Header, body, err)
	}
}

// A socket that doesn't open or can't be tracked leaves the server running, with a warning
// and a check that stays false. A listener that was opened is closed again.
func TestStartRefused(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		change func(*fakes)
		closed bool
	}{
		"API's socket": {func(fake *fakes) { fake.API = strings.ToUpper(fake.Path) }, false},
		"invalid": {func(fake *fakes) {
			fake.Validate = func(string) error { return errRefused }
		}, false},
		"no socket": {func(fake *fakes) {
			fake.Listen = func(context.Context, string) (net.Listener, error) {
				return nil, errRefused
			}
		}, false},
		"no folder": {func(fake *fakes) {
			file := filepath.Join(filepath.Dir(fake.Path), "file")
			if os.WriteFile(file, nil, 0o600) == nil {
				fake.Path = filepath.Join(file, "run", "link.sock")
			}
		}, false},
		"not tracked": {func(fake *fakes) {
			fake.Add = func(string, string) error { return errRefused }
		}, true},
	} {
		listener := new(listening)
		fake := newFakes(t, listener)
		test.change(fake)

		log, logs := quiet()
		requireOK(t, supervisorlink.Start(t.Context(), log, fake.Options, gateway(echo))())

		check, has := fake.Checks[key]

		if !has || check(t.Context()) ||
			!strings.Contains(logs.String(), "could not open link.sock") ||
			listener.closed.Load() != test.closed {
			t.Errorf("%s: check present %t, closed %t, log %q",
				name, has, listener.closed.Load(), logs)
		}
	}
}

// A socket that stops accepting ends only the supervisor link: the server logs it, and
// stopping doesn't wait for anything.
func TestStartServeFails(t *testing.T) {
	t.Parallel()

	fake := newFakes(t, new(listening))
	logs := new(lockedLog)
	log := slog.New(slog.NewTextHandler(logs, nil))
	stop := supervisorlink.Start(t.Context(), log, fake.Options, gateway(echo))

	for !strings.Contains(logs.String(), "stopped listening on link.sock") {
		select {
		case <-t.Context().Done():
			t.Fatalf("no warning: %s", logs)
		case <-time.After(10 * time.Millisecond):
		}
	}

	requireOK(t, stop())
}

// requireOK fails the test with err.
func requireOK(t *testing.T, err error) {
	t.Helper()

	if err != nil {
		t.Error(err)
	}
}

// listenUnix opens a real socket, for the tests that send a request.
func listenUnix(ctx context.Context, path string) (net.Listener, error) {
	var lc net.ListenConfig

	return lc.Listen(ctx, "unix", path)
}

// Only the connections that Own accepts get an answer, and the gateway never sees the
// others.
func TestStartOwn(t *testing.T) {
	t.Setenv("TMPDIR", "/tmp")

	for name, own := range map[string]bool{"own": true, "another user": false} {
		var calls atomic.Int32

		answer := gateway(func(
			_ context.Context, writer http.ResponseWriter, _ io.Reader, _ string,
		) {
			calls.Add(1)

			_, _ = io.WriteString(writer, "answered")
		})

		fake := newFakes(t, nil)
		fake.Listen = listenUnix
		fake.Own = func(net.Conn) bool { return own }

		log, _ := quiet()
		stop := supervisorlink.Start(t.Context(), log, fake.Options, answer)
		client := fixture{client: clientTo(fake.Path), stop: nil, done: nil}

		_, got, err := client.fetch(t, route, "hi", nil)

		requireOK(t, stop())

		if (err == nil) != own || (got == "answered") != own || (calls.Load() == 1) != own {
			t.Errorf("%s: answer %q, error %v, gateway called %d times",
				name, got, err, calls.Load())
		}
	}
}

// The folder of the socket is private afterward, whatever it was before.
func TestStartFolderMode(t *testing.T) {
	t.Parallel()

	fake := newFakes(t, new(listening))
	folder := filepath.Join(filepath.Dir(fake.Path), "run")
	fake.Path = filepath.Join(folder, "link.sock")

	err := os.Mkdir(folder, 0o750)
	if err != nil {
		t.Fatal(err)
	}

	before, err := os.Stat(folder)
	if err != nil || before.Mode().Perm() != 0o750 {
		t.Skipf("no such modes here: %v", err)
	}

	log, _ := quiet()
	requireOK(t, supervisorlink.Start(t.Context(), log, fake.Options, gateway(echo))())

	info, err := os.Stat(folder)
	if err != nil || info.Mode().Perm() != 0o700 {
		t.Errorf("the socket's folder: %v, %v, want 0700", info, err)
	}
}

// Each model request counts until its answer ends, and the check is true once the socket
// is open and tracked.
func TestStartCounts(t *testing.T) {
	t.Setenv("TMPDIR", "/tmp")

	var running atomic.Int32

	entered, release := make(chan struct{}), make(chan struct{})
	answer := gateway(func(_ context.Context, writer http.ResponseWriter, _ io.Reader, _ string) {
		close(entered)

		_ = http.NewResponseController(writer).Flush()

		<-release
	})

	fake := newFakes(t, nil)
	fake.Listen = listenUnix
	fake.Count = counting(&running)

	log, _ := quiet()
	stop := supervisorlink.Start(t.Context(), log, fake.Options, answer)

	check := fake.Checks[key]
	if check == nil || !check(t.Context()) {
		t.Fatal("the check isn't true after the socket opened and was tracked")
	}

	client := fixture{client: clientTo(fake.Path), stop: nil, done: nil}
	status := make(chan int, 1)

	go func() {
		got, _, _ := client.fetch(t, route, "hi", nil)
		status <- got
	}()

	<-entered

	if got := running.Load(); got != 1 {
		t.Errorf("%d requests during the answer, want 1", got)
	}

	close(release)
	<-status
	requireOK(t, stop())

	if got := running.Load(); got != 0 {
		t.Errorf("%d requests after the answer, want 0", got)
	}
}

// Safety: a stop that cuts a model request returns an error, so that the server doesn't
// exit with success. One whose request ends in time returns none.
func TestStartCutRequest(t *testing.T) {
	t.Setenv("TMPDIR", "/tmp")

	for name, limit := range map[string]time.Duration{
		"ends in time": time.Minute, "still runs at the limit": 100 * time.Millisecond,
	} {
		entered, release := make(chan struct{}), make(chan struct{})
		model := gateway(func(ctx context.Context, _ http.ResponseWriter, _ io.Reader, _ string) {
			close(entered)

			select {
			case <-release:
			case <-ctx.Done():
			}
		})

		fake := newFakes(t, nil)
		fake.Listen, fake.Stop = listenUnix, health.NewStop(limit)

		log, _ := quiet()
		stop := supervisorlink.Start(t.Context(), log, fake.Options, model)
		client := fixture{client: clientTo(fake.Path), stop: nil, done: nil}
		answered := make(chan struct{})

		go func() {
			defer close(answered)

			_, _, _ = client.fetch(t, route, "hi", nil)
		}()

		<-entered

		cut := limit < time.Minute
		if !cut {
			go func() {
				<-fake.Stop.Asked()
				close(release)
			}()
		}

		err := stop()
		if errors.Is(err, context.DeadlineExceeded) != cut || !cut && err != nil {
			t.Errorf("%s: %v", name, err)
		}

		<-answered
	}
}

// counting is a Count that keeps the number of requests that are being answered.
func counting(running *atomic.Int32) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			running.Add(1)
			defer running.Add(-1)

			next.ServeHTTP(writer, request)
		})
	}
}

type saving func(context.Context, worker.Report) error

func (s saving) SaveWorkerReport(ctx context.Context, report worker.Report) error {
	return s(ctx, report)
}

const reportRoute = "/v1/worker-reports"

// startReports runs Start with a save of reports, sends a first report, and returns once
// that's being saved. The channel that it returns closes once the report has an answer or
// its connection has gone.
func startReports(
	t *testing.T, fake *fakes, save saving, saved <-chan struct{},
) (fixture, func() error, <-chan struct{}) {
	t.Helper()

	fake.Listen, fake.Reports = listenUnix, workers.New(save)

	log, _ := quiet()
	stop := supervisorlink.Start(t.Context(), log, fake.Options, nil)
	client := fixture{client: clientTo(fake.Path), stop: nil, done: nil}
	answered := make(chan struct{})

	go func() {
		defer close(answered)

		_, _, _ = client.fetch(t, reportRoute, reportBody, nil)
	}()

	<-saved

	return client, stop, answered
}

// Reports don't count as the requests that a restart waits for. Once the server takes no
// more, a report gets no save.
func TestReportDrain(t *testing.T) {
	t.Setenv("TMPDIR", "/tmp")

	var (
		running, saves atomic.Int32
		drained        atomic.Bool
	)

	saved, release := make(chan struct{}, 2), make(chan struct{})
	fake := newFakes(t, nil)
	fake.Count = counting(&running)
	fake.AdmitReport = func() bool { return !drained.Load() }

	client, stop, answered := startReports(t, fake, func(context.Context, worker.Report) error {
		saves.Add(1)

		saved <- struct{}{}

		<-release

		return nil
	}, saved)

	if got := running.Load(); got != 0 {
		t.Errorf("a report counts as %d requests", got)
	}

	drained.Store(true)
	close(release)

	next := strings.Replace(reportBody, `"sequence":1`, `"sequence":2`, 1)
	status, answer, err := client.fetch(t, reportRoute, next, nil)

	requireOK(t, stop())
	<-answered

	if err != nil || status != http.StatusServiceUnavailable ||
		!strings.Contains(answer, "workers-unavailable") || saves.Load() != 1 {
		t.Errorf("after the drain: %d %s, %v, %d saves", status, answer, err, saves.Load())
	}
}

// A stop cancels a save that's still running, and doesn't return until that save has, also
// once it has cut the connection.
func TestStopWaitsForReport(t *testing.T) {
	t.Setenv("TMPDIR", "/tmp")

	saved, release := make(chan struct{}, 1), make(chan struct{})
	ended := make(chan error, 1)
	fake := newAdmitting(t)
	fake.Stop = health.NewStop(time.Second)
	_, stop, answered := startReports(t, fake,
		func(ctx context.Context, _ worker.Report) error {
			saved <- struct{}{}

			<-ctx.Done()

			ended <- ctx.Err()

			<-release

			return nil
		}, saved)
	stopped := make(chan struct{})

	go func() {
		defer close(stopped)

		err := stop()
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Error("a stop that cut the report:", err)
		}
	}()

	err := <-ended
	if !errors.Is(err, context.Canceled) {
		t.Errorf("the save: %v", err)
	}

	<-answered

	select {
	case <-stopped:
		t.Error("the stop left a save behind")
	case <-time.After(200 * time.Millisecond):
	}

	close(release)
	<-stopped
}

// newAdmitting returns options whose server takes every report.
func newAdmitting(t *testing.T) *fakes {
	t.Helper()

	fake := newFakes(t, nil)
	fake.AdmitReport = func() bool { return true }

	return fake
}
