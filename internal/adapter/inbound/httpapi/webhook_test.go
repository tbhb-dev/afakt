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
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

// The webhook's limits are net/http's own deadlines on real sockets, which a synctest
// bubble can't hold. So the tests here wait in real time, each with a deadline.

// serveWebhooks runs a server whose webhook's route is handler, and returns that route's
// address and what ends the server.
func serveWebhooks(t *testing.T, handler http.HandlerFunc) (string, func()) {
	t.Helper()

	api := newAPI("127.0.0.1", "")
	api.Webhook, api.WebhookAddress = handler, "127.0.0.1:0"

	addresses, done := make(chan string, 1), make(chan error, 1)
	log := slog.New(listening{
		slog.NewTextHandler(t.Output(), nil), addresses, "listening for webhooks",
	})
	ctx, cancel := context.WithCancel(context.WithoutCancel(t.Context()))

	go func() { done <- api.Serve(ctx, log) }()

	stop := sync.OnceFunc(func() {
		cancel()

		err := <-done
		if err != nil {
			t.Error(err)
		}
	})
	t.Cleanup(stop)

	select {
	case address := <-addresses:
		return address, stop
	case err := <-done:
		t.Fatal(err)

		return "", nil
	}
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

// Safety: the listener has at most 100 open connections. Liveness: the next one gets its
// turn when one of them closes.
func TestWebhookConnections(t *testing.T) {
	t.Parallel()

	busy, held := make(chan struct{}), make(chan struct{})
	address, _ := serveWebhooks(t, func(http.ResponseWriter, *http.Request) {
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

	address, _ := serveWebhooks(t, func(writer http.ResponseWriter, _ *http.Request) {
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

	address, _ := serveWebhooks(t, func(writer http.ResponseWriter, request *http.Request) {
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
	address, stop := serveWebhooks(t, func(writer http.ResponseWriter, _ *http.Request) {
		busy <- struct{}{}

		<-held
		writer.WriteHeader(http.StatusAccepted)
	})

	conn := begin(t, address, hook+"\r\n", 10*time.Second)

	<-busy

	stopped := make(chan struct{})

	go func() {
		defer close(stopped)

		stop()
	}()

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

	<-stopped
}

// A server that can't open the webhook's port ends, names both settings, and leaves no
// other listener open.
func TestWebhookPortTaken(t *testing.T) {
	t.Parallel()

	var listen net.ListenConfig

	taken, err := listen.Listen(t.Context(), tcpNetwork, "127.0.0.1:0")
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
	want := fmt.Sprintf("%s of server.webhook_address and server.webhook_port", taken.Addr())

	if !errors.Is(err, syscall.EADDRINUSE) || !strings.Contains(err.Error(), want) {
		t.Error("want an error that names both settings:", err)
	}

	_, err = os.Lstat(socket)
	if !os.IsNotExist(err) {
		t.Errorf("the socket after it: %v", err)
	}
}
