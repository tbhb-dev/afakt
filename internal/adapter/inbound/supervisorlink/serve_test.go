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
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/inbound/supervisorlink"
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
		return supervisorlink.ServeWithin(ctx, listener, gateway(slow), timeout)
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
	running := start(t, serving(anyone,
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

	// Shutdown alone would wait 2 seconds before anything ends the request.
	if waited := time.Since(stopped); waited > time.Second {
		t.Errorf("the request ended after %s", waited)
	}

	answer, err := io.ReadAll(response.Body)
	if string(answer) != "part" || err == nil {
		t.Errorf("a cut answer looks like %q, %v", answer, err)
	}

	err = <-running.done
	if err != nil {
		t.Errorf("stop: %v", err)
	}
}

// A gateway that doesn't stop can't keep Serve from returning.
func TestStuckGateway(t *testing.T) {
	t.Setenv("TMPDIR", "/tmp")

	release := make(chan struct{})
	defer close(release)

	running := start(t, serving(anyone, waiting(release)))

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
