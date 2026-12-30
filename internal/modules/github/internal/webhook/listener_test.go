// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package httpapi_test

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

// The webhook's time limits are net/http's own deadlines on real sockets, which a synctest
// bubble can't hold. So the tests here wait in real time, each with a deadline.

// serveWebhooks runs a server with socket whose webhook's route is handler. It returns
// that route's address, what ends the server, and what's closed once the server has ended.
func serveWebhooks(
	t *testing.T, socket string, handler http.HandlerFunc,
) (string, func(), <-chan struct{}) {
	t.Helper()

	api := newAPI("127.0.0.1", socket)
	api.Webhook, api.WebhookAddress = handler, "127.0.0.1:0"

	addresses, ended := make(chan string, 1), make(chan struct{})
	log := slog.New(listening{
		slog.NewTextHandler(t.Output(), nil), addresses, "listening for webhooks",
	})
	ctx, cancel := context.WithCancel(context.WithoutCancel(t.Context()))

	var err error

	go func() {
		defer close(ended)

		err = api.Serve(ctx, log)
	}()

	stop := sync.OnceFunc(func() {
		cancel()
		<-ended
		requireOK(t, err)
	})
	t.Cleanup(stop)

	var address string

	select {
	case address = <-addresses:
	case <-ended:
		t.Fatal(err)
	}

	return address, stop, ended
}

// begin connects to address, and writes sent. The connection has wait to be answered.
func begin(t *testing.T, address, sent string, wait time.Duration) net.Conn {
	t.Helper()

	var dialer net.Dialer

	conn, err := dialer.DialContext(t.Context(), tcpNetwork, address)
	if err != nil {
		t.Fatal(err)

		return nil
	}

	t.Cleanup(func() { _ = conn.Close() })
	requireOK(t, conn.SetDeadline(time.Now().Add(wait)))

	_, err = io.WriteString(conn, sent)
	requireOK(t, err)

	return conn
}

// answer returns the status of the response on conn, or 0 without one.
func answer(conn net.Conn) int {
	response, err := http.ReadResponse(bufio.NewReader(conn), nil)
	if err != nil {
		return 0
	}

	_ = response.Body.Close()

	return response.StatusCode
}

const hook = "POST /webhooks/github HTTP/1.1\r\nHost: a\r\n"

// apiRoutes returns each pattern in the API's code, so that a route that a later change adds
// is in it too.
func apiRoutes(t *testing.T) []string {
	t.Helper()

	files, _ := filepath.Glob("*.go")

	var source []byte

	for _, file := range files {
		data, err := os.ReadFile(filepath.Clean(file))
		requireOK(t, err)

		if !strings.HasSuffix(file, "_test.go") {
			source = append(source, data...)
		}
	}

	literal := regexp.MustCompile(`"(?:(?:GET|POST|PUT|PATCH|DELETE) )?/[^" ]*"`)

	return literal.FindAllString(string(source), -1)
}

// Safety: the webhook's address has no route but the webhook's, and neither the API's port
// nor its socket has that one.
func TestWebhookAddressHasOneRoute(t *testing.T) {
	t.Parallel()

	free, err := new(net.ListenConfig).Listen(t.Context(), tcpNetwork, "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)

		return
	}

	requireOK(t, free.Close())

	socket := filepath.Join(socketFolder(t), "server.sock")
	api := newAPI("127.0.0.1", socket)
	api.WebhookAddress = free.Addr().String()
	api.Webhook = http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})
	tcp, _, _ := run(t, api, new(strings.Builder))

	routes := apiRoutes(t)
	if len(routes) < 20 {
		t.Fatal("the list of routes is too short", routes)
	}

	refused := func(network, address, target string) {
		t.Helper()

		status, body := ask(t, network, address, target)
		if status != http.StatusBadRequest && status != http.StatusNotFound &&
			status != http.StatusMethodNotAllowed &&
			status != http.StatusTemporaryRedirect {
			t.Errorf("%s at %s: %d %s", target, address, status, body)
		}
	}

	others := []string{
		`"/healthz"`, `"/readyz"`, `"/"`, `"/assets/app.js"`, `"GET /webhooks/github"`,
		`"OPTIONS *"`, // net/http answers it with 200 by itself.
	}
	// The mux redirects these two before it matches a route.
	routes = append(routes, `"POST //webhooks/github"`, `"/webhooks/../healthz"`)
	for _, pattern := range append(routes, others...) {
		method, path, named := strings.Cut(strings.Trim(pattern, `"`), " ")
		if !named {
			method, path = http.MethodGet, method
		}

		if method+path != "POST/webhooks/github" {
			path = regexp.MustCompile(`\{[^}]*\}`).ReplaceAllString(path, "x")
			refused(tcpNetwork, api.WebhookAddress, method+" "+path)
		}
	}

	refused(tcpNetwork, tcp, "POST /webhooks/github")
	refused(unixNetwork, socket, "POST /webhooks/github")
}

// Safety: without an address, the server opens no listener for webhooks.
func TestNoWebhookAddress(t *testing.T) {
	t.Parallel()

	api := newAPI("127.0.0.1", "")
	api.Webhook = http.NotFoundHandler()

	var logs strings.Builder

	_, stop, _ := run(t, api, &logs)
	stop()

	if strings.Contains(logs.String(), "listening for webhooks") {
		t.Error("expected the API's listener alone:", logs.String())
	}
}

// Safety: the listener has at most 100 open connections. Liveness: the next one gets its
// turn when one of them closes.
func TestWebhookConnections(t *testing.T) {
	t.Parallel()

	busy, held := make(chan struct{}), make(chan struct{})
	address, _, _ := serveWebhooks(t, "", func(http.ResponseWriter, *http.Request) {
		busy <- struct{}{}

		<-held
	})

	const request = hook + "Connection: close\r\n\r\n"

	for range 100 {
		begin(t, address, request, time.Minute)
		<-busy
	}

	begin(t, address, request, time.Minute)

	select {
	case <-busy:
		t.Fatal("a 101st connection reached the handler")
	case <-time.After(time.Second):
	}

	held <- struct{}{} // One handler returns, and its connection closes.

	select {
	case <-busy:
	case <-time.After(3 * time.Second):
		t.Error("no room after a connection closed")
	}

	close(held)
}

// Safety: a header has at most 16 KiB. Liveness: an unfinished one ends after 2 seconds.
func TestWebhookHeader(t *testing.T) {
	t.Parallel()

	address, _, _ := serveWebhooks(t, "", func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusNoContent)
	})

	for size, want := range map[int]int{8 << 10: 204, 17 << 10: 431, 32 << 10: 431} {
		header := "X-Filler: " + strings.Repeat("a", size) + "\r\n\r\n"

		if status := answer(begin(t, address, hook+header, 4*time.Second)); status != want {
			t.Errorf("a header of %d bytes gets %d, want %d", size, status, want)
		}
	}

	// Less than the 5 seconds that ReadTimeout would give it.
	_, err := io.ReadAll(begin(t, address, hook, 4*time.Second))
	if errors.Is(err, os.ErrDeadlineExceeded) {
		t.Error("an unfinished header is still open")
	}
}

// Safety: the time for a body doesn't cancel a request without one, or with all of it,
// whose handler takes longer. Liveness: a body that takes more than 3 seconds is refused.
func TestWebhookBodyTime(t *testing.T) {
	t.Parallel()

	address, _, _ := serveWebhooks(t, "", func(writer http.ResponseWriter, request *http.Request) {
		_, err := io.ReadAll(request.Body)
		if err != nil {
			writer.WriteHeader(http.StatusRequestTimeout)

			return
		}

		select {
		case <-request.Context().Done():
			writer.WriteHeader(http.StatusGone)
		case <-time.After(3500 * time.Millisecond):
			writer.WriteHeader(http.StatusNoContent)
		}
	})

	for name, test := range map[string]struct {
		sent string
		wait time.Duration
		want int
	}{
		"no body":   {"\r\n", time.Minute, http.StatusNoContent},
		"full body": {"Content-Length: 2\r\n\r\n{}", time.Minute, http.StatusNoContent},
		// Less than the 5 seconds that ReadTimeout would give it.
		"slow body": {"Content-Length: 2\r\n\r\n{", 4500 * time.Millisecond, 408},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			if status := answer(begin(t, address, hook+test.sent, test.wait)); status != test.want {
				t.Error("got", status, "want", test.want)
			}
		})
	}
}

// Liveness: a webhook that's in flight when the server ends still gets its answer.
func TestWebhookInFlight(t *testing.T) {
	t.Parallel()

	busy, held := make(chan struct{}), make(chan struct{})
	address, stop, ended := serveWebhooks(t, "", func(writer http.ResponseWriter, _ *http.Request) {
		busy <- struct{}{}

		<-held
		writer.WriteHeader(http.StatusAccepted)
	})

	conn := begin(t, address, hook+"\r\n", 10*time.Second)

	<-busy

	go stop()

	var dialer net.Dialer
	// The drain has begun once the listener is closed.
	for deadline := time.Now().Add(4 * time.Second); ; <-time.After(10 * time.Millisecond) {
		other, err := dialer.DialContext(t.Context(), tcpNetwork, address)
		if err != nil {
			break
		}

		requireOK(t, other.Close())

		if time.Now().After(deadline) {
			t.Fatal("the listener is still open")
		}
	}

	close(held)

	if status := answer(conn); status != http.StatusAccepted {
		t.Error("the webhook in flight gets", status)
	}

	<-ended
}

// trickle sends a header that never ends to address, one byte each second, and connects
// again after each end, until ctx ends. It counts the connections that write now, and those
// that the server closed.
func trickle(ctx context.Context, address string, writing, closed *atomic.Int64) {
	var dialer net.Dialer

	dialer.Timeout = time.Second

	for ctx.Err() == nil {
		conn, err := dialer.DialContext(ctx, tcpNetwork, address)
		if err != nil {
			<-time.After(100 * time.Millisecond)

			continue
		}

		writing.Add(1)

		if trickleOn(ctx, conn, hook+"X-Slow: a") {
			closed.Add(1)
		}

		writing.Add(-1)

		_ = conn.Close()
	}
}

// trickleOn writes head to conn, one byte each second and then its last one for ever. It
// returns true once the server closes conn, and false once ctx ends.
func trickleOn(ctx context.Context, conn net.Conn, head string) bool {
	for sent := 0; ctx.Err() == nil; sent++ {
		_, err := conn.Write([]byte{head[min(sent, len(head)-1)]})
		// The wait for an end of the connection is also the second between two bytes.
		err = errors.Join(err, conn.SetReadDeadline(time.Now().Add(time.Second)))
		if err == nil {
			_, err = conn.Read(make([]byte, 1))
		}

		if !errors.Is(err, os.ErrDeadlineExceeded) {
			return true
		}
	}

	return false
}

// Liveness: the API answers while a thousand clients each send one byte every second, and a
// webhook gets through once they're gone.
func TestSlowWebhookClients(t *testing.T) {
	t.Parallel()

	socket := filepath.Join(socketFolder(t), "server.sock")
	address, _, _ := serveWebhooks(t, socket, func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusAccepted)
	})
	ctx, leave := context.WithCancel(t.Context())

	var (
		clients         sync.WaitGroup
		writing, closed atomic.Int64
	)

	defer clients.Wait()
	defer leave()

	for range 1000 {
		clients.Go(func() { trickle(ctx, address, &writing, &closed) })
	}

	// Closed ones show that the server accepted them, and the others still press on it.
	for deadline := time.Now().Add(30 * time.Second); closed.Load() < 100 || writing.Load() < 100; {
		if time.Now().After(deadline) {
			t.Fatal("closed", closed.Load(), "and writing", writing.Load())
		}

		<-time.After(10 * time.Millisecond)
	}

	if status, body := ask(t, unixNetwork, socket, "GET /api/v1/health"); status != http.StatusOK {
		t.Error("the API answers", status, body)
	}

	leave()
	clients.Wait()

	after := begin(t, address, hook+"\r\n", 30*time.Second)
	if status := answer(after); status != http.StatusAccepted {
		t.Error("a webhook after the slow clients gets", status)
	}
}

// flood sends webhooks to address until ctx ends. A slow one has a signature and doesn't
// send all of its body, so the server waits for it. sent gets a value after each request
// that's out.
func flood(ctx context.Context, address string, slow bool, sent chan<- struct{}) {
	request := hook + "Content-Length: 9\r\n"
	if slow {
		request += "X-Hub-Signature-256: sha256=00\r\n\r\n{"
	} else {
		request += "\r\n"
	}

	var dialer net.Dialer

	dialer.Timeout = time.Second

	for ctx.Err() == nil {
		conn, err := dialer.DialContext(ctx, tcpNetwork, address)
		if err == nil {
			sendAndWait(conn, request, sent)
		}

		<-time.After(10 * time.Millisecond)
	}
}

// sendAndWait writes request, and closes conn once the server has, or after 5 seconds.
func sendAndWait(conn net.Conn, request string, sent chan<- struct{}) {
	defer func() { _ = conn.Close() }()

	_, err := io.WriteString(conn, request)
	if err != nil || conn.SetReadDeadline(time.Now().Add(5*time.Second)) != nil {
		return
	}

	select {
	case sent <- struct{}{}:
	default:
	}

	_, _ = io.Copy(io.Discard, conn)
}

// Liveness: after SIGHUP, the server ends although requests keep arriving at the webhook's
// address, some of them slow.
//
//nolint:paralleltest // SIGHUP would drain the servers of the other tests, too.
func TestSIGHUPDuringWebhookFlood(t *testing.T) {
	// This also keeps a signal after the server's end from ending the test.
	hangups := make(chan os.Signal, 1)
	signal.Notify(hangups, syscall.SIGHUP)
	t.Cleanup(func() { signal.Stop(hangups) })

	// As the receiver does, it reads the body of a signed request alone.
	address, _, ended := serveWebhooks(t, "", func(writer http.ResponseWriter, req *http.Request) {
		if req.Header.Get("X-Hub-Signature-256") != "" {
			_, _ = io.ReadAll(req.Body)
		}

		writer.WriteHeader(http.StatusUnauthorized)
	})
	ctx, leave := context.WithCancel(t.Context())

	var clients sync.WaitGroup

	defer clients.Wait()
	defer leave()

	sent := make(chan struct{}, 1)
	// A slow request takes 3 seconds, so one of these four is in flight at each moment.
	for index := range 8 {
		clients.Go(func() { flood(ctx, address, index%2 == 0, sent) })

		select {
		case <-sent:
		case <-time.After(10 * time.Second):
			t.Fatal("no request is out")
		}

		<-time.After(375 * time.Millisecond)
	}

	self, err := os.FindProcess(os.Getpid())
	requireOK(t, err)
	requireOK(t, self.Signal(syscall.SIGHUP))

	select {
	case <-ended:
	case <-time.After(15 * time.Second):
		t.Error("the server goes on")
	}
}

// A server that can't open the webhook's port ends, names both settings, and leaves no
// other listener open.
func TestWebhookPortTaken(t *testing.T) {
	t.Parallel()

	taken, err := new(net.ListenConfig).Listen(t.Context(), tcpNetwork, "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)

		return
	}

	t.Cleanup(func() { _ = taken.Close() })

	socket := filepath.Join(socketFolder(t), "server.sock")
	api := newAPI("127.0.0.1", socket)
	api.Webhook, api.WebhookAddress = http.NotFoundHandler(), taken.Addr().String()

	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()

	err = api.Serve(ctx, slog.New(slog.DiscardHandler))
	// On a busy computer, the check before the listener can miss the program there, and the
	// listener then refuses the port. So only the address and the settings are certain.
	want := fmt.Sprintf("%s of server.webhook_address and server.webhook_port: ", taken.Addr())

	if !errors.Is(err, syscall.EADDRINUSE) || !strings.Contains(err.Error(), want) {
		t.Error("want a taken port, with both settings:", err)
	}

	_, err = os.Lstat(socket)
	if !os.IsNotExist(err) {
		t.Errorf("the socket after it: %v", err)
	}
}
