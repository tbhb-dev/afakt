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
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/inbound/httpapi"
)

// The webhook's time limits are net/http's own deadlines on real sockets, which a synctest
// bubble can't hold. So the tests here wait in real time, each with a deadline.

// serveWebhooks runs a server whose webhook's route is handler, and returns it with that
// route's address.
func serveWebhooks(t *testing.T, handler http.HandlerFunc) (*httpapi.Server, string) {
	t.Helper()

	api := newAPI("127.0.0.1", "")
	api.Webhook, api.WebhookAddress = handler, "127.0.0.1:0"

	addresses, done := make(chan string, 1), make(chan error, 1)
	log := slog.New(listening{
		slog.NewTextHandler(t.Output(), nil), addresses, "listening for webhooks",
	})
	ctx, cancel := context.WithCancel(context.WithoutCancel(t.Context()))

	go func() { done <- api.Serve(ctx, log) }()

	t.Cleanup(func() {
		cancel()

		err := <-done
		if err != nil {
			t.Error(err)
		}
	})

	var address string

	select {
	case address = <-addresses:
	case err := <-done:
		done <- nil // The cleanup waits for a result, too.

		t.Fatal(err)
	}

	return api, address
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

// Liveness: an unfinished header and an unfinished body end, after the 5 seconds that the
// API's port gives them.
func TestWebhookTimeLimits(t *testing.T) {
	t.Parallel()

	_, address := serveWebhooks(t, func(writer http.ResponseWriter, request *http.Request) {
		_, err := io.ReadAll(request.Body)
		if err != nil {
			writer.WriteHeader(http.StatusRequestTimeout)
		}
	})

	for name, sent := range map[string]string{
		"header": hook, "body": hook + "Content-Length: 2\r\n\r\n{",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			_, err := io.ReadAll(begin(t, address, sent, 8*time.Second))
			if errors.Is(err, os.ErrDeadlineExceeded) {
				t.Error("the request is still open")
			}
		})
	}
}

// Safety: a webhook in flight counts as a running request, so that the server waits for it
// after SIGHUP.
func TestWebhookCounts(t *testing.T) {
	t.Parallel()

	busy, held := make(chan struct{}), make(chan struct{})
	api, address := serveWebhooks(t, func(writer http.ResponseWriter, _ *http.Request) {
		busy <- struct{}{}

		<-held
		writer.WriteHeader(http.StatusAccepted)
	})

	conn := begin(t, address, hook+"\r\n", 10*time.Second)

	<-busy

	if running := api.Requests.Running(); running != 1 {
		t.Error("requests that run:", running)
	}

	close(held)

	if status := answer(conn); status != http.StatusAccepted {
		t.Error("the webhook gets", status)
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
	// Only the check before the listener says that something answers.
	want := fmt.Sprintf("%s of server.webhook_address and server.webhook_port: "+
		"something answers there already", taken.Addr())

	if !errors.Is(err, syscall.EADDRINUSE) || !strings.Contains(err.Error(), want) {
		t.Error("want the check's error, with both settings:", err)
	}

	_, err = os.Lstat(socket)
	if !os.IsNotExist(err) {
		t.Errorf("the socket after it: %v", err)
	}
}
