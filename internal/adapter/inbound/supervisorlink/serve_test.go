// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisorlink_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/inbound/supervisorlink"
	"go.tbhb.dev/afakt/internal/app/workers"
	"go.tbhb.dev/afakt/internal/domain/worker"
	"go.tbhb.dev/afakt/internal/support/health"
)

const (
	route = "/v1/llm/requests"

	contentType = "Content-Type"
	host        = "X-Forwarded-Host"
	workload    = "Afakt-Workload-Id"
	profile     = "Afakt-Profile"
)

// gateway is a fake of the LLM gateway.
type gateway func(ctx context.Context, writer http.ResponseWriter, message io.Reader, who string)

func (g gateway) Serve(
	ctx context.Context, writer http.ResponseWriter, message io.Reader, workloadID, named string,
) {
	g(ctx, writer, message, workloadID+" "+named)
}

// echo answers with the names and the message that arrived.
func echo(_ context.Context, writer http.ResponseWriter, message io.Reader, who string) {
	_, _ = io.WriteString(writer, who+" ")
	_, _ = io.Copy(writer, message)
}

// waiting sends the head of an answer, and nothing more until release closes.
func waiting(release chan struct{}) gateway {
	return func(_ context.Context, writer http.ResponseWriter, _ io.Reader, _ string) {
		_ = http.NewResponseController(writer).Flush()

		<-release
	}
}

func anyone(net.Conn) bool { return true }

// endingWith serves next on a listener that stop ends.
func endingWith(stop *health.Stop, next gateway) func(context.Context, net.Listener) error {
	return func(ctx context.Context, listener net.Listener) error {
		var opts supervisorlink.Options

		opts.Stop = stop

		return supervisorlink.ServeWithin(ctx, listener, opts, next, time.Minute)
	}
}

// fixture is a server on a real socket, and a client of it.
type fixture struct {
	client *http.Transport
	stop   context.CancelFunc
	done   chan error // What Serve returned.
}

// start runs serve on a new socket. The test's end stops it. Tests set TMPDIR to
// /tmp first, which keeps the socket's path short under Bazel.
func start(t *testing.T, serve func(context.Context, net.Listener) error) fixture {
	t.Helper()

	path := filepath.Join(t.TempDir(), "s")

	var lc net.ListenConfig

	listener, err := lc.Listen(t.Context(), "unix", path)
	if err != nil {
		t.Fatal(err)
	}

	transport := clientTo(path)

	ctx, stop := context.WithCancel(t.Context())
	done := make(chan error, 1)

	go func() { done <- serve(ctx, listener) }()

	t.Cleanup(stop)
	t.Cleanup(transport.CloseIdleConnections)

	return fixture{client: transport, stop: stop, done: done}
}

// clientTo returns a client of the socket at path.
func clientTo(path string) *http.Transport {
	var protocols http.Protocols

	protocols.SetUnencryptedHTTP2(true)

	var dialer net.Dialer

	//nolint:exhaustruct_v5 // Go's defaults.
	return &http.Transport{
		Protocols: &protocols,
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return dialer.DialContext(ctx, "unix", path)
		},
	}
}

func serving(own func(net.Conn) bool, next gateway) func(context.Context, net.Listener) error {
	return func(ctx context.Context, listener net.Listener) error {
		var opts supervisorlink.Options

		opts.Own = own

		return supervisorlink.Serve(ctx, slog.New(slog.DiscardHandler), listener, opts, next)
	}
}

// send posts body with the headers of a good request, after change.
func (f fixture) send(
	t *testing.T, path, body string, change func(http.Header),
) (*http.Response, error) {
	t.Helper()

	request, err := http.NewRequestWithContext(t.Context(), http.MethodPost,
		"http://afakt"+path, strings.NewReader(body))
	if err != nil {
		return nil, err //nolint:wrapcheck // The test reports it.
	}

	request.Header = http.Header{
		contentType: {"message/http"},
		host:        {"llm.afakt.internal"},
		workload:    {"wl_1-A"},
		profile:     {"not checked/here"},
	}
	if change != nil {
		change(request.Header)
	}

	return f.client.RoundTrip(request) //nolint:wrapcheck // The test compares it.
}

// fetch sends a request and returns the status and the whole answer.
func (f fixture) fetch(
	t *testing.T, path, body string, change func(http.Header),
) (int, string, error) {
	t.Helper()

	response, err := f.send(t, path, body, change)
	if err != nil {
		return 0, "", err
	}

	defer func() { _ = response.Body.Close() }()

	answer, err := io.ReadAll(response.Body)

	return response.StatusCode, string(answer), err
}

func TestRequests(t *testing.T) {
	t.Setenv("TMPDIR", "/tmp")

	running := start(t, serving(anyone, echo))

	set := func(name string, values ...string) func(http.Header) {
		return func(header http.Header) { header[name] = values }
	}

	for name, test := range map[string]struct {
		path   string
		change func(http.Header)
		status int
		answer string // How it starts.
	}{
		"good":             {route, nil, 200, "wl_1-A not checked/here hi"},
		"longest ID":       {route, set(workload, strings.Repeat("a", 64)), 200, "aaa"},
		"no type":          {route, set(contentType), 400, contentType},
		"other type":       {route, set(contentType, "text/plain"), 400, contentType},
		"two types":        {route, set(contentType, "message/http", "message/http"), 400, contentType},
		"no host":          {route, set(host), 400, host},
		"other host":       {route, set(host, "example.com"), 400, host},
		"two hosts":        {route, set(host, "llm.afakt.internal", "a"), 400, host},
		"no workload":      {route, set(workload), 400, workload},
		"empty workload":   {route, set(workload, ""), 400, workload},
		"long workload":    {route, set(workload, strings.Repeat("a", 65)), 400, workload},
		"strange workload": {route, set(workload, "a/b"), 400, workload},
		"two workloads":    {route, set(workload, "a", "a"), 400, workload},
		"no profile":       {route, set(profile), 400, profile},
		"two profiles":     {route, set(profile, "a", "a"), 400, profile},
		"API":              {"/api/v1/secrets", nil, 404, ""},
		"health":           {"/healthz", nil, 404, ""},
	} {
		status, answer, err := running.fetch(t, test.path, "hi", test.change)
		if err != nil || status != test.status || !strings.HasPrefix(answer, test.answer) {
			t.Errorf("%s: %d %q, %v", name, status, answer, err)
		}
	}
}

// A handler may take longer than both timeouts, to read and to write. The
// timers are net/http's own, so this waits in real time.
func TestSlowGateway(t *testing.T) {
	t.Setenv("TMPDIR", "/tmp")

	const timeout = 200 * time.Millisecond

	slow := func(ctx context.Context, writer http.ResponseWriter, message io.Reader, who string) {
		<-time.After(3 * timeout)
		echo(ctx, writer, message, who)
	}
	running := start(t, func(ctx context.Context, listener net.Listener) error {
		var opts supervisorlink.Options

		return supervisorlink.ServeWithin(ctx, listener, opts, gateway(slow), timeout)
	})

	body := strings.Repeat("a", 5<<20)

	status, answer, err := running.fetch(t, route, body, nil)
	if err != nil || status != http.StatusOK || answer != "wl_1-A not checked/here "+body {
		t.Errorf("%d with %d bytes, %v", status, len(answer), err)
	}
}

func TestStopDuringAnswer(t *testing.T) {
	t.Setenv("TMPDIR", "/tmp")

	ended := make(chan struct{})
	running := start(t, endingWith(health.NewStop(time.Second),
		func(ctx context.Context, writer http.ResponseWriter, _ io.Reader, _ string) {
			_, _ = io.WriteString(writer, "part")
			_ = http.NewResponseController(writer).Flush()

			<-ctx.Done()
			close(ended)
			panic(http.ErrAbortHandler) // As the forwarder does.
		}))

	response, err := running.send(t, route, "hi", nil)
	if err != nil {
		t.Fatal(err)

		return
	}

	defer func() { _ = response.Body.Close() }()

	stopped := time.Now()

	running.stop()
	<-ended

	if waited := time.Since(stopped); waited < time.Second || waited > 6*time.Second {
		t.Errorf("the request ended after %s", waited)
	}

	answer, err := io.ReadAll(response.Body)
	if string(answer) != "part" || err == nil {
		t.Errorf("a cut answer looks like %q, %v", answer, err)
	}

	err = <-running.done
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("stop: %v", err)
	}
}

// A gateway that doesn't stop can't keep Serve from returning.
func TestStuckGateway(t *testing.T) {
	t.Setenv("TMPDIR", "/tmp")

	release := make(chan struct{})
	defer close(release)

	running := start(t, endingWith(health.NewStop(time.Second), waiting(release)))

	response, err := running.send(t, route, "hi", nil)
	if err != nil {
		t.Fatal(err)

		return
	}

	defer func() { _ = response.Body.Close() }()

	running.stop()

	err = <-running.done
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("stop: %v", err)
	}
}

// A connection that never sends a request doesn't delay the end.
func TestStopBesideUnused(t *testing.T) {
	t.Setenv("TMPDIR", "/tmp")

	running := start(t, serving(anyone, echo))

	unused, err := running.client.DialContext(t.Context(), "unix", "")
	if err != nil || unused == nil {
		panic(err) // t.Fatal doesn't end the flow for nilaway.
	}

	t.Cleanup(func() { _ = unused.Close() })

	// The server takes connections in their order, so it has the unused one after this.
	status, _, err := running.fetch(t, route, "hi", nil)
	if err != nil || status != http.StatusOK {
		t.Fatalf("%d, %v", status, err)
	}

	running.client.CloseIdleConnections()

	stopped := time.Now()

	running.stop()

	err = <-running.done
	if waited := time.Since(stopped); err != nil || waited > time.Second {
		t.Errorf("stopped after %s: %v", waited, err)
	}
}

// A request that runs when the server ends still gets its answer, also over HTTP/2. A new
// one on the same connection gets status 503.
func TestStopKeepsAnswer(t *testing.T) {
	t.Setenv("TMPDIR", "/tmp")

	release, stop := make(chan struct{}), health.NewStop(time.Minute)
	running := start(t, endingWith(stop,
		func(_ context.Context, writer http.ResponseWriter, _ io.Reader, _ string) {
			_ = http.NewResponseController(writer).Flush()

			<-release

			_, _ = io.WriteString(writer, "done")
		}))

	response, err := running.send(t, route, "hi", nil)
	if err != nil {
		t.Fatal(err)

		return
	}

	defer func() { _ = response.Body.Close() }()

	running.stop()

	<-stop.Asked()

	status, _, err := running.fetch(t, route, "hi", nil)
	if err != nil || status != http.StatusServiceUnavailable {
		t.Errorf("a new request: %d, %v", status, err)
	}

	close(release)

	answer, err := io.ReadAll(response.Body)
	if string(answer) != "done" || err != nil {
		t.Errorf("answer %q, %v", answer, err)
	}

	err = <-running.done
	if err != nil {
		t.Errorf("stop: %v", err)
	}
}

func TestOwn(t *testing.T) {
	t.Setenv("TMPDIR", "/tmp")

	var asked atomic.Int32

	// Refuses the first connection alone.
	running := start(t, serving(func(net.Conn) bool { return asked.Add(1) > 1 }, echo))

	_, _, err := running.fetch(t, "/v1/worker-reports", "hi", nil)
	if err == nil {
		t.Error("another user got an answer")
	}

	status, _, err := running.fetch(t, route, "hi", nil)
	if err != nil || status != http.StatusOK {
		t.Errorf("after a refusal: %d, %v", status, err)
	}

	_, _, err = start(t, serving(nil, echo)).fetch(t, route, "hi", nil)
	if err == nil {
		t.Error("without a check, a connection got an answer")
	}
}

// One connection takes 16 requests at a time, so a client needs another one
// for the next.
func TestStreams(t *testing.T) {
	t.Setenv("TMPDIR", "/tmp")

	var conns atomic.Int32

	release := make(chan struct{})
	counted := func(net.Conn) bool { return conns.Add(1) > 0 }
	running := start(t, serving(counted, waiting(release)))

	defer close(release)

	for count := range 17 {
		response, err := running.send(t, route, "hi", nil)
		if err != nil {
			t.Fatal(err)

			return
		}

		defer func() { _ = response.Body.Close() }()

		if got := int(conns.Load()); got != 1+count/16 {
			t.Errorf("%d requests at once: %d connections", count+1, got)
		}
	}
}

func TestListenerFails(t *testing.T) {
	t.Setenv("TMPDIR", "/tmp")

	running := start(t, func(ctx context.Context, listener net.Listener) error {
		_ = listener.Close()

		return serving(anyone, echo)(ctx, listener)
	})

	err := <-running.done
	if !errors.Is(err, net.ErrClosed) {
		t.Errorf("closed listener: %v", err)
	}
}

const reportBody = `{"id":"worker_01kc000000e008000000000001","name":"studio","version":"dev",
	"run":3,"sequence":1,"labels":{"os":"linux","architecture":"amd64","hypervisor":""},
	"capacity":{"cpus":4,"memory":"8GiB","workloads":2},
	"allocatable":{"cpus":2,"memory":"4GiB","workloads":1},"workloadOverhead":{"memory":"1MiB"},
	"conditions":[{"type":"Ready","status":"true","reason":""}]}`

type savedReports chan struct{}

func (saved savedReports) SaveWorkerReport(context.Context, worker.Report) error {
	saved <- struct{}{}

	return nil
}

// The stream deadlines belong to net/http on the real socket.
func reportServer(t *testing.T, limit time.Duration) (fixture, savedReports, string) {
	t.Helper()

	saved := make(savedReports, 2)

	var opts supervisorlink.Options

	path := make(chan string, 1)
	opts.Reports, opts.AdmitReport = workers.New(saved), func() bool { return true }
	running := start(t, func(ctx context.Context, listener net.Listener) error {
		path <- listener.Addr().String()

		return supervisorlink.ServeWithin(ctx, listener, opts, nil, limit)
	})

	return running, saved, <-path
}

func (f fixture) report(t *testing.T, body string) {
	t.Helper()

	status, answer, err := f.fetch(t, "/v1/worker-reports", body, nil)
	if err != nil || status != http.StatusOK || answer != "{}" {
		t.Errorf("report: %d %q, %v", status, answer, err)
	}
}

func TestReportAnswer(t *testing.T) {
	t.Setenv("TMPDIR", "/tmp")

	const limit = 200 * time.Millisecond

	running, _, _ := reportServer(t, limit)
	started := time.Now()

	running.report(t, reportBody)

	// No upper bound, because a busy runner can take seconds. A missing answer ends the test.
	if elapsed := time.Since(started); elapsed < limit {
		t.Errorf("answer after %s", elapsed)
	}
}

func TestReportStop(t *testing.T) {
	t.Setenv("TMPDIR", "/tmp")

	// The limit is far away, so only the next report and the stop can end the wait.
	running, saved, path := reportServer(t, 10*time.Minute)
	await := func(done <-chan struct{}) {
		select {
		case <-done:
		case <-time.After(time.Minute):
			t.Fatal("report took more than a minute")
		}
	}
	first, second := make(chan struct{}), make(chan struct{})

	go func() { running.report(t, reportBody); close(first) }()

	await(saved)

	// Only the original connection can carry the next report.
	err := os.Remove(path)
	if err != nil {
		t.Fatal(err)
	}

	next := strings.Replace(reportBody, `"sequence":1`, `"sequence":2`, 1)
	go func() { running.report(t, next); close(second) }()

	await(first)
	running.stop()
	await(second)

	err = <-running.done
	if err != nil {
		t.Fatal(err)
	}
}

// Only a whole report that follows the schema, of at most 64 KiB, gets saved. Another
// worker's name is a conflict.
func TestReportRefusals(t *testing.T) {
	t.Setenv("TMPDIR", "/tmp")

	var (
		opts  supervisorlink.Options
		saved []worker.Report // The handlers of one test run one after the other.
	)

	opts.AdmitReport = func() bool { return true }
	opts.Reports = workers.New(refusingOther(&saved))
	running := start(t, func(ctx context.Context, listener net.Listener) error {
		return supervisorlink.ServeWithin(ctx, listener, opts, nil, 100*time.Millisecond)
	})
	send := func(body string, status int, want string) {
		t.Helper()

		got, answer, err := running.fetch(t, "/v1/worker-reports", body, nil)
		if err != nil || got != status || !strings.Contains(answer, want) {
			t.Errorf("%.300s: %d %s, %v, want %d %s", body, got, answer, err, status, want)
		}
	}

	full := reportBody + strings.Repeat(" ", (64<<10)-len(reportBody))
	for _, body := range badReports(full) {
		send(body, 400, "invalid-request")
	}

	if len(saved) != 0 {
		t.Fatalf("saved %v", saved)
	}

	send(full, 200, "{}")

	next := strings.Replace(reportBody, `"sequence":1`, `"sequence":2`, 1)
	send(strings.Replace(next, "studio", "other", 1), 409, "name-in-use")
	send(strings.Replace(next, "8GiB", "9GiB", 1), 200, "{}")

	if len(saved) != 2 || saved[1].Capacity.MemoryBytes != 9<<30 {
		t.Errorf("saved %v", saved)
	}
}

// refusingOther saves every report, except a rename of the first worker to "other".
func refusingOther(saved *[]worker.Report) saving {
	return func(_ context.Context, report worker.Report) error {
		if report.Name == "other" && report.ID == "worker_01kc000000e008000000000001" &&
			report.Sequence == 2 {
			return worker.ErrNameInUse
		}

		*saved = append(*saved, report)

		return nil
	}
}

// badReports are reportBody with one thing wrong in each. full is reportBody at the limit.
func badReports(full string) []string {
	wrong := [][2]string{
		{`"run":3`, `"run":0`},
		{`"sequence":1`, `"sequence":1,"other":1`},
		{`"amd64"`, `"amd64","x":"x"`},
		{`"sequence":1`, `"sequence":0`},
		{`"version":"dev",`, ""},
		{`"run":3`, `"run":"3"`},
		{`"name"`, `"name":"same","name"`},
		{"}]}", "}]}!"},
		{"worker_0", "worker_8"},
		{"8GiB", "0.5GiB"},
		{"1MiB", "9223372036854775808B"},
		{"true", "false"},
		{`"reason":""`, `"reason":"busy"`},
		{reportBody, full + " "},
	}
	bad := make([]string, 0, len(wrong))

	for _, pair := range wrong {
		bad = append(bad, strings.Replace(reportBody, pair[0], pair[1], 1))
	}

	return bad
}
