// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build unix

package server

import (
	"bufio"
	"context"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// socketFolder returns a private folder whose path is short enough for a socket.
func socketFolder(t *testing.T) string {
	t.Helper()

	//nolint:usetesting // Bazel's own folder is too long for a socket.
	folder, err := os.MkdirTemp("/tmp", "afakt")
	requireOK(t, err)
	t.Cleanup(func() { requireOK(t, os.RemoveAll(folder)) })

	return folder
}

// leaveSocket leaves a socket file behind, as a killed server does.
func leaveSocket(t *testing.T, path string) {
	t.Helper()

	listener, err := net.ListenUnix(unixNetwork, &net.UnixAddr{Name: path, Net: unixNetwork})
	requireOK(t, err)
	listener.SetUnlinkOnClose(false)
	requireOK(t, listener.Close())
}

func TestLeftoverSocket(t *testing.T) {
	t.Parallel()

	// afakt makes its own folder private before it looks for a leftover.
	runtime := filepath.Join(socketFolder(t), "run")
	requireOK(t, os.Mkdir(runtime, 0o755)) // #nosec G301 -- Exercise the repair.

	cfg := listenerConfig("127.0.0.1", filepath.Join(runtime, "server.sock"))
	cfg.Folders.Runtime = runtime

	leaveSocket(t, cfg.Server.Socket)
	checkListeners(t, cfg, 2)

	info, err := os.Stat(runtime)
	if err != nil || info.Mode().Perm() != folderMode {
		t.Errorf("folder after the start: %v, %v", info, err)
	}
}

func TestSocketInUse(t *testing.T) {
	t.Parallel()

	path := filepath.Join(socketFolder(t), "server.sock")

	first, err := listenSocket(t.Context(), path)
	requireOK(t, err)

	defer func() { _ = first.Close() }()

	before, err := os.Lstat(path)
	if err != nil || before.Mode() != fs.ModeSocket|socketMode {
		t.Fatalf("new socket: %v, %v", before, err)
	}

	err = serveAll(t.Context(), nil, []endpoint{{unixNetwork, path, nil}}, nil)
	if !errors.Is(err, errSocketInUse) || !strings.Contains(err.Error(), path) {
		t.Errorf("second server: %v", err)
	}

	after, err := os.Lstat(path)
	if err != nil || !os.SameFile(before, after) {
		t.Errorf("socket of the first server: %v, %v", after, err)
	}
}

func TestSocketKept(t *testing.T) {
	t.Parallel()

	folder := socketFolder(t)
	leftover := filepath.Join(folder, "leftover")
	leaveSocket(t, leftover)

	file, link := filepath.Join(folder, "file"), filepath.Join(folder, "link")
	shared := filepath.Join(folder, "shared")

	requireOK(t, os.WriteFile(file, nil, socketMode))
	requireOK(t, os.Symlink(leftover, link))
	requireOK(t, os.Mkdir(shared, 0o755)) // #nosec G301 -- Others can read this folder.

	open := filepath.Join(shared, "server.sock")
	leaveSocket(t, open)

	for path, want := range map[string]error{
		file: errNotSocket, link: errNotSocket, open: errKeptSocket,
	} {
		_, err := listenSocket(t.Context(), path)

		_, missing := os.Lstat(path)
		if !errors.Is(err, want) || missing != nil {
			t.Errorf("%s: got %v, want %v and the file: %v", path, err, want, missing)
		}
	}

	seen, err := os.Lstat(leftover)
	if err != nil || seen == nil {
		t.Fatal(err)

		return
	}

	// Another server took the path after the probe.
	requireOK(t, os.Remove(leftover))
	leaveSocket(t, leftover)

	err = removeSocket(leftover, seen)
	if !errors.Is(err, errKeptSocket) {
		t.Errorf("replaced socket: %v", err)
	}

	root, err := os.Lstat("/")
	if err != nil || owned(root) != (os.Geteuid() == 0) {
		t.Errorf("owner of the root folder: %v", err)
	}
}

const statusSocket = "AFAKT_TEST_STATUS_SOCKET"

// Only a real process shows its own number, and leaves its socket when it's killed.
//
//nolint:paralleltest // Until it runs its program, a new process holds the sockets of other tests.
func TestServerStatus(t *testing.T) {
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
		child := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestServerStatus$", "-test.timeout=1m")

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
