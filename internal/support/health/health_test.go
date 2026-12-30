// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package health_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/support/health"
)

// A service without a setting isn't asked, and the answer doesn't name it.
func TestEnable(t *testing.T) {
	t.Parallel()

	up := func(context.Context) bool { return true }
	checks := health.Checks{}
	checks.Enable("configured", true, up)
	checks.Enable("absent", false, nil)

	response := httptest.NewRecorder()
	request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/readyz", nil)
	health.Handler(t.Context(), http.NotFoundHandler(), checks).ServeHTTP(response, request)

	body := response.Body.String()
	if response.Code != http.StatusOK || !strings.HasPrefix(body, `{"configured":true}`) {
		t.Errorf("got %d %s", response.Code, body)
	}
}

func TestNotReadyWhileStopping(t *testing.T) {
	t.Parallel()

	service, stop := context.WithCancel(t.Context())
	stop()

	checks := health.Checks{"up": func(context.Context) bool { return true }}
	response := httptest.NewRecorder()
	request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/readyz", nil)
	checks.Health(service, http.StatusServiceUnavailable)(response, request)

	if response.Code != http.StatusServiceUnavailable {
		t.Errorf("got %d %s", response.Code, response.Body)
	}
}

func TestReadiness(t *testing.T) {
	t.Parallel()

	for _, down := range []string{"temporal", "postgresql", "nats", ""} {
		checks := health.Checks{}
		want := map[string]bool{}

		for _, name := range []string{"temporal", "postgresql", "nats"} {
			want[name] = name != down
			checks[name] = func(context.Context) bool { return name != down }
		}

		status := http.StatusOK
		if down != "" {
			status = http.StatusServiceUnavailable
		}

		response := httptest.NewRecorder()
		request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/readyz", nil)
		checks.Health(t.Context(), http.StatusServiceUnavailable)(response, request)

		var states map[string]bool

		err := json.Unmarshal(response.Body.Bytes(), &states)
		if err != nil {
			t.Fatal(err)
		}

		if response.Code != status || !maps.Equal(states, want) {
			t.Fatalf("down %q: %d %v", down, response.Code, states)
		}
	}
}

// logged passes on the address that Serve logs once it listens.
type logged struct {
	slog.Handler

	address chan string
}

func (l logged) Handle(_ context.Context, record slog.Record) error {
	record.Attrs(func(attr slog.Attr) bool {
		if attr.Key == "address" {
			l.address <- attr.Value.String()
		}

		return true
	})

	return nil
}

func (logged) Enabled(context.Context, slog.Level) bool { return true }

// status returns the status of the answer to a GET of address.
func status(ctx context.Context, t *testing.T, address string) int {
	t.Helper()

	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil || request == nil {
		t.Fatal(err)

		return 0 // for nilaway, which doesn't see that Fatal ends the test
	}

	answer, err := http.DefaultClient.Do(request)
	if err != nil || answer == nil {
		t.Fatal(err)

		return 0 // for nilaway, as above
	}

	_ = answer.Body.Close()

	return answer.StatusCode
}

// A worker answers only the two probes, and a second one can't have its port.
func TestServe(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	log := logged{slog.DiscardHandler, make(chan string, 1)}
	ended := make(chan error, 1)

	go func() { ended <- health.Serve(ctx, slog.New(log), 0) }()

	address := <-log.address

	for path, want := range map[string]int{
		"/healthz": http.StatusOK, "/readyz": http.StatusOK,
		"/": http.StatusNotFound, "/api/v1/health": http.StatusNotFound,
	} {
		if got := status(ctx, t, "http://"+address+path); got != want {
			t.Errorf("%s: %d, want %d", path, got, want)
		}
	}

	_, text, _ := strings.Cut(address, ":")

	port, err := strconv.ParseUint(text, 10, 16)
	if err != nil {
		t.Fatal(err)
	}

	err = health.Serve(ctx, slog.New(slog.DiscardHandler), uint16(port))
	if err == nil || !strings.HasPrefix(err.Error(), "listen on port "+text) {
		t.Errorf("on a port in use: %v", err)
	}

	cancel()

	err = <-ended
	if err != nil && !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

// running runs a server of handler on listener until stop.
func running(
	t *testing.T, listener net.Listener, handler http.Handler,
) (context.CancelFunc, <-chan error) {
	t.Helper()

	ctx, stop := context.WithCancel(t.Context())
	t.Cleanup(stop)

	ended := make(chan error, 1)

	go func() {
		log := slog.New(slog.DiscardHandler)
		ended <- health.Run(ctx, log, listener, health.Server(handler), "listening")
	}()

	return stop, ended
}

func listen(t *testing.T) net.Listener {
	t.Helper()

	var lc net.ListenConfig

	listener, err := lc.Listen(t.Context(), "tcp4", "127.0.0.1:0")
	if err != nil || listener == nil {
		t.Fatal(err)
		panic(err) // for nilaway, as above
	}

	return listener
}

// dial opens a connection to listener that sends nothing.
func dial(t *testing.T, listener net.Listener) net.Conn {
	t.Helper()

	var dialer net.Dialer

	conn, err := dialer.DialContext(t.Context(), "tcp4", listener.Addr().String())
	if err != nil || conn == nil {
		t.Fatal(err)
		panic(err) // for nilaway, as above
	}

	t.Cleanup(func() { _ = conn.Close() })

	return conn
}

// closed waits until the server closes conn.
func closed(t *testing.T, conn net.Conn) {
	t.Helper()

	err := conn.SetReadDeadline(time.Now().Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}

	_, err = conn.Read(make([]byte, 1))
	if !errors.Is(err, io.EOF) {
		t.Errorf("an unused connection: %v", err)
	}
}

// A connection that never sends a request doesn't delay the end.
func TestEndBesideUnused(t *testing.T) {
	t.Parallel()

	listener := listen(t)
	stop, ended := running(t, listener, http.NotFoundHandler())
	unused := dial(t, listener)

	// The server takes connections in their order, so it has the unused one after this.
	status(t.Context(), t, "http://"+listener.Addr().String())

	started := time.Now()

	stop()

	err := <-ended
	if waited := time.Since(started); err != nil || waited > health.Timeout/2 {
		t.Errorf("ended after %s: %v", waited, err)
	}

	closed(t, unused)
}

// holding hands over its second connection only after release.
type holding struct {
	net.Listener

	calls         int
	held, release chan struct{}
}

func (l *holding) Accept() (net.Conn, error) {
	conn, err := l.Listener.Accept()

	if l.calls++; l.calls == 2 {
		close(l.held)
		<-l.release
	}

	return conn, err //nolint:wrapcheck // The server compares it.
}

// A connection that the server takes only while it ends doesn't delay the end either.
func TestEndBesideLateConnection(t *testing.T) {
	t.Parallel()

	listener := &holding{Listener: listen(t), held: make(chan struct{}), release: make(chan struct{})}
	stop, ended := running(t, listener, http.NotFoundHandler())
	first := dial(t, listener)
	late := dial(t, listener)

	<-listener.held
	stop()
	closed(t, first) // The server has closed what it had.
	close(listener.release)

	err := <-ended
	if err != nil {
		t.Error(err)
	}

	closed(t, late)
}

// A request that runs when the server ends still gets its answer.
func TestEndDuringRequest(t *testing.T) {
	t.Parallel()

	entered, release := make(chan struct{}), make(chan struct{})
	listener := listen(t)
	stop, ended := running(t, listener, http.HandlerFunc(
		func(writer http.ResponseWriter, _ *http.Request) {
			close(entered)
			<-release

			_, _ = io.WriteString(writer, "done")
		}))
	unused := dial(t, listener)
	answered := make(chan string, 1)

	go func() {
		request, _ := http.NewRequestWithContext(
			t.Context(), http.MethodGet, "http://"+listener.Addr().String(), nil)

		response, err := http.DefaultClient.Do(request)
		if err != nil {
			answered <- err.Error()

			return
		}

		defer func() { _ = response.Body.Close() }()

		body, err := io.ReadAll(response.Body)
		answered <- fmt.Sprint(string(body), " ", err)
	}()

	<-entered
	stop()
	closed(t, unused) // The server is ending now.
	close(release)

	if answer := <-answered; answer != "done <nil>" {
		t.Errorf("answer %q", answer)
	}

	err := <-ended
	if err != nil {
		t.Error(err)
	}
}

// A request that outlasts the limit is still an error. This takes the whole limit.
func TestEndBesideStuckRequest(t *testing.T) {
	t.Parallel()

	entered, release := make(chan struct{}), make(chan struct{})
	defer close(release)

	listener := listen(t)
	stop, ended := running(t, listener, http.HandlerFunc(
		func(http.ResponseWriter, *http.Request) {
			close(entered)
			<-release
		}))
	conn := dial(t, listener)

	_, err := io.WriteString(conn, "GET / HTTP/1.1\r\nHost: afakt\r\n\r\n")
	if err != nil {
		t.Fatal(err)
	}

	<-entered
	stop()

	err = <-ended
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("stop: %v", err)
	}
}
