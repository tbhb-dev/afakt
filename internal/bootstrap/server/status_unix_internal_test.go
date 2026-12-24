// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build unix

package server

import (
	"bufio"
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/outbound/serverapi"
	"go.tbhb.dev/afakt/internal/domain/port"
)

const statusSocket = "AFAKT_TEST_STATUS_SOCKET"

func wantStatus(t *testing.T, socket string, pid, requests int) {
	t.Helper()

	client := serverapi.New(func() (string, error) { return socket, nil })
	want := port.ServerStatus{Version: "v1", PID: pid, Requests: requests}

	got, err := client.ServerStatus(t.Context())
	if err != nil || got != want {
		t.Errorf("status: got %+v, %v, want %+v", got, err, want)
	}
}

// Only a real process shows its own number, and leaves its socket when it's killed.
func TestServerStatus(t *testing.T) {
	t.Parallel()

	// The test starts itself again as the server.
	if socket := os.Getenv(statusSocket); socket != "" {
		log := slog.New(slog.NewTextHandler(os.Stdout, nil))
		requireOK(t, serve(t.Context(), log, listenerConfig("127.0.0.1", socket), nil, nil, nil))

		return
	}

	socket := filepath.Join(socketFolder(t), "server.sock")

	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()

	for range 2 {
		//nolint:gosec // This test binary.
		child := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestServerStatus$")

		child.Env = append(os.Environ(), statusSocket+"="+socket)

		output, err := child.StdoutPipe()
		requireOK(t, err)
		requireOK(t, child.Start())

		lines := bufio.NewScanner(output)
		for lines.Scan() && !strings.Contains(lines.Text(), "address="+socket) {
			t.Log(lines.Text())
		}

		wantStatus(t, socket, child.Process.Pid, 0)
		requireOK(t, child.Process.Kill())

		_ = child.Wait() // Reports the kill.
	}
}

func TestStatusCount(t *testing.T) {
	t.Parallel()

	socket := filepath.Join(socketFolder(t), "server.sock")
	addresses := make(chan string, 2)
	log := slog.New(listenerLog{slog.Default().Handler(), addresses})
	tcp := serveSecrets(t, log, addresses, socket, nil)

	status, body := caller(t, "tcp", tcp)("/api/v1/server")
	if status != http.StatusForbidden || !strings.Contains(body, "not-allowed") {
		t.Errorf("over TCP: %d %s", status, body)
	}

	wantStatus(t, socket, os.Getpid(), 0)

	conn, err := new(net.Dialer).DialContext(t.Context(), "tcp", tcp)
	if err != nil {
		t.Fatal(err)

		return
	}

	defer func() { _ = conn.Close() }()

	requireOK(t, conn.SetDeadline(time.Now().Add(5*time.Second)))

	// The server asks for the body once the webhook reads it.
	_, err = io.WriteString(conn, "POST /webhooks/github HTTP/1.1\r\nHost: afakt\r\n"+
		"X-Hub-Signature-256: wrong\r\nExpect: 100-continue\r\nContent-Length: 4\r\n\r\n")
	requireOK(t, err)

	answers := bufio.NewReader(conn)
	expect := func(want int) {
		t.Helper()

		answer, err := http.ReadResponse(answers, nil)
		requireOK(t, err)
		requireOK(t, answer.Body.Close())

		if answer.StatusCode != want {
			t.Errorf("webhook: %s, want %d", answer.Status, want)
		}
	}

	expect(http.StatusContinue)

	_, err = io.WriteString(conn, "{}")
	requireOK(t, err)
	wantStatus(t, socket, os.Getpid(), 1)

	_, err = io.WriteString(conn, "{}")
	requireOK(t, err)
	expect(http.StatusUnauthorized)
	wantStatus(t, socket, os.Getpid(), 0)
}
