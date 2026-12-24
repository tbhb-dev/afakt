// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build unix

package server

import (
	"bufio"
	"bytes"
	"context"
	"database/sql"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/inbound/httpapi"
	"go.tbhb.dev/afakt/internal/adapter/outbound/store/storetest"
	"go.tbhb.dev/afakt/internal/app/secrets"
)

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
		cfg := listenerConfig("127.0.0.1", socket)
		requireOK(t, serve(t.Context(), log, cfg, nil, nil, nil,
			new(secrets.Creator), new(httpapi.Requests)))

		return
	}

	socket := filepath.Join(socketFolder(t), "server.sock")

	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()

	for range 2 {
		//nolint:gosec // This test binary.
		child := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestServerStatus$",
			"-test.timeout=1m")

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

	status, body := caller(t, "tcp", tcp)("GET /api/v1/server", "")
	if status != http.StatusForbidden || !strings.Contains(body, "not-allowed") {
		t.Errorf("over TCP: %d %s", status, body)
	}

	wantStatus(t, socket, os.Getpid(), 0)

	finish := halfWebhook(t, tcp)
	wantStatus(t, socket, os.Getpid(), 1)
	finish()
	wantStatus(t, socket, os.Getpid(), 0)
}

// halfWebhook returns once the server works on a webhook that has sent half its
// body. The function that it returns sends the rest, and expects the answer. The
// server allows five seconds for both.
func halfWebhook(t *testing.T, tcp string) func() {
	t.Helper()

	conn, err := new(net.Dialer).DialContext(t.Context(), "tcp", tcp)
	if err != nil {
		t.Fatal(err)

		return nil
	}

	t.Cleanup(func() { _ = conn.Close() })
	requireOK(t, conn.SetDeadline(time.Now().Add(5*time.Second)))

	answers := bufio.NewReader(conn)
	expect := func(send string, want int) {
		t.Helper()

		_, err := io.WriteString(conn, send)
		requireOK(t, err)

		answer, err := http.ReadResponse(answers, nil)
		requireOK(t, err)
		requireOK(t, answer.Body.Close())

		if answer.StatusCode != want {
			t.Errorf("webhook: %s, want %d", answer.Status, want)
		}
	}

	// The server asks for the body once the webhook reads it.
	expect("POST /webhooks/github HTTP/1.1\r\nHost: afakt\r\nX-Hub-Signature-256: wrong\r\n"+
		"Expect: 100-continue\r\nContent-Length: 4\r\n\r\n", http.StatusContinue)

	_, err = io.WriteString(conn, "{}")
	requireOK(t, err)

	return func() { expect("{}", http.StatusUnauthorized) }
}

//nolint:paralleltest // The signal reaches the server of each test in this process.
func TestSIGHUPWaitsForRequest(t *testing.T) {
	// This also keeps a signal after the server's end from ending the test.
	hangups := make(chan os.Signal, 1)
	signal.Notify(hangups, syscall.SIGHUP)
	t.Cleanup(func() { signal.Stop(hangups) })

	socket := filepath.Join(socketFolder(t), "server.sock")
	addresses := make(chan string, 2)
	log := slog.New(listenerLog{slog.Default().Handler(), addresses})
	ended := make(chan error, 1)

	go func() {
		ended <- serve(t.Context(), log, listenerConfig("127.0.0.1", socket), nil,
			[]byte("signing-key"), nil, new(secrets.Creator), new(httpapi.Requests))
	}()

	tcp := <-addresses
	if other := <-addresses; tcp == socket {
		tcp = other
	}

	finish := halfWebhook(t, tcp)

	for range 2 {
		requireOK(t, syscall.Kill(os.Getpid(), syscall.SIGHUP))
		<-hangups
	}

	status, body := caller(t, "tcp", tcp)("GET /api/v1/health", "")
	if status != http.StatusOK {
		t.Errorf("another request after SIGHUP: %d %s", status, body)
	}

	wantStatus(t, socket, os.Getpid(), 1)
	finish()

	select {
	case err := <-ended:
		requireOK(t, err)
	case <-time.After(10 * time.Second):
		t.Error("the server still runs without a request")
	}
}

func readFile(t *testing.T, path string) []byte {
	t.Helper()

	data, err := os.ReadFile(path) // #nosec G304 -- In a test's own folder.
	requireOK(t, err)

	return data
}

func TestTry(t *testing.T) {
	t.Parallel()

	cfg := listenerConfig("127.0.0.1", "")
	cfg.Folders.Store = filepath.Join(socketFolder(t), "run")
	path := filepath.Join(cfg.Folders.Store, databaseFile)
	previous, folder := path+".previous", filepath.Join(cfg.Folders.Store, "try")

	addresses := make(chan string, 2)
	log := slog.New(listenerLog{slog.Default().Handler(), addresses})
	discard := slog.New(slog.DiscardHandler)

	requireOK(t, Try(t.Context(), discard, cfg))

	left, err := os.ReadDir(cfg.Folders.Store)
	if err != nil || len(left) != 0 {
		t.Errorf("a try without a database left %v, %v", left, err)
	}

	// Another server runs, and a killed try left its folder.
	cfg.Server.Socket = filepath.Join(cfg.Folders.Store, "server.sock")
	serveSecrets(t, log, addresses, cfg.Server.Socket, nil)
	requireOK(t, os.MkdirAll(filepath.Join(folder, databaseFile), folderMode))

	database, version := earlierDatabase(t, path)
	tryUnfinished(t, database, path, func() { requireOK(t, Try(t.Context(), discard, cfg)) })
	wantStatus(t, cfg.Server.Socket, os.Getpid(), 0)

	var kept, tables int

	const query = `SELECT version, (SELECT count(*) FROM sqlite_schema WHERE name = 'unfinished')
		FROM schema_migrations`
	requireOK(t, storetest.OpenSQL(t, "sqlite", previous).
		QueryRowContext(t.Context(), query).Scan(&kept, &tables))

	if kept != version || tables != 0 {
		t.Errorf("the copy has migration %d and %d unfinished tables, want %d and 0",
			kept, tables, version)
	}

	// A version that can't use the database keeps the earlier copy.
	_, err = database.ExecContext(t.Context(), "UPDATE schema_migrations SET version = 999")
	requireOK(t, err)

	before := readFile(t, previous)

	ctx, cancel := context.WithTimeout(t.Context(), tryLimit/2)
	defer cancel()

	err = Try(ctx, discard, cfg)
	if err == nil || !strings.Contains(err.Error(), "999") {
		t.Errorf("a newer database: %v", err)
	}

	_, err = os.Lstat(folder)
	if !errors.Is(err, fs.ErrNotExist) || !bytes.Equal(before, readFile(t, previous)) {
		t.Errorf("the failed try left its folder or changed the copy: %v", err)
	}
}

// tryUnfinished checks that try leaves the file of a database alone while another
// connection has an unfinished change.
func tryUnfinished(t *testing.T, database *sql.DB, path string, try func()) {
	t.Helper()

	change, err := database.BeginTx(t.Context(), nil)
	requireOK(t, err)
	_, err = change.ExecContext(t.Context(), "CREATE TABLE unfinished (id integer)")
	requireOK(t, err)

	before := readFile(t, path)

	try()

	if !bytes.Equal(before, readFile(t, path)) {
		t.Error("the try changed the database")
	}

	requireOK(t, change.Rollback())
}
