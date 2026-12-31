// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afakt_test

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/support/testkit"
)

// The test ends kills first starts, and spreads the first migrationKills of them
// over the time that the migrations take. The others come later in the start. On
// a busy machine, all of them can miss a transaction. Up to mostKills, more kills
// then follow, each as soon as a transaction runs, until one interrupts it.
const kills, migrationKills, mostKills = 12, 10, 60

// look separates two looks at the server's files.
const look = 100 * time.Microsecond

func TestKilledFirstStart(t *testing.T) {
	t.Parallel()

	binary := testkit.Binary(t, os.Getenv("AFAKT_SERVER_TEST_BINARY"))
	root := shortFolder(t)

	// A slow machine migrates for longer, so a whole start sets the moments.
	server := startServer(t, binary, filepath.Join(root, "whole"))
	migrating := server.migrating(t)
	server.kill()

	interrupted, number := 0, 0

	for ; number < kills || interrupted == 0 && number < mostKills; number++ {
		folder := filepath.Join(root, strconv.Itoa(number))

		server = startServer(t, binary, folder)
		server.awaitDatabase(t)

		if number < kills {
			<-time.After(migrating * time.Duration(number) / migrationKills)
		} else {
			server.awaitTransaction(t)
		}

		server.kill()

		if exists(server.journal()) {
			interrupted++
		}

		server = startServer(t, binary, folder)

		err := <-server.ready
		if err != nil {
			t.Errorf("the start after kill %d: %v", number, err)
		}

		server.kill()
	}

	t.Logf("%d of %d kills interrupted migrations of %s", interrupted, number, migrating)

	if interrupted == 0 {
		t.Error("no kill interrupted the migrations")
	}
}

// shortFolder stands in for t.TempDir where there's a /tmp, because a socket's
// path has a limit there, and Bazel's own folder is too long for it.
func shortFolder(t *testing.T) string {
	t.Helper()

	// On Windows, /tmp has no drive, and the server needs an absolute folder.
	root, err := filepath.Abs("/tmp")
	if err != nil {
		return t.TempDir()
	}

	folder, err := os.MkdirTemp(root, "afakt") //nolint:usetesting // See above.
	if err != nil {
		return t.TempDir()
	}

	t.Cleanup(func() { _ = os.RemoveAll(folder) })

	return folder
}

type serverRun struct {
	cmd      *exec.Cmd
	database string
	ready    <-chan error // Gets nil once the server listens.
}

func startServer(t *testing.T, binary, folder string) serverRun {
	t.Helper()

	err := os.MkdirAll(folder, 0o700)
	if err != nil {
		t.Fatal(err)
	}

	cmd := serverCommand(t.Context(), binary, folder, "0")

	return runServer(t, cmd, filepath.Join(folder, "run"))
}

// serverCommand returns the command that starts the server with its files in folder.
// The end of ctx also ends the server that afakt runs beside itself on Windows.
func serverCommand(ctx context.Context, binary, folder, port string, args ...string) *exec.Cmd {
	args = append(args, "--port="+port, "--no-user-config")
	cmd := exec.CommandContext(ctx, binary, args...) // #nosec G204 G702 -- Test binary.
	cmd.Env = []string{"AFAKT_STORAGE_ASSETS=" + folder, "HOME=" + folder}
	//nolint:contextcheck // The context has ended by then.
	cmd.Cancel = func() error { return killTree(cmd) }

	return cmd
}

func runServer(t *testing.T, cmd *exec.Cmd, folder string) serverRun {
	t.Helper()

	logs, err := cmd.StderrPipe()
	if err != nil {
		t.Fatal(err)
	}

	err = cmd.Start()
	if err != nil {
		t.Fatal(err)
	}

	ready := make(chan error, 1)

	go func() {
		var log bytes.Buffer

		_, _, err := testkit.AwaitTCP(io.TeeReader(logs, &log))
		if err != nil {
			err = fmt.Errorf("%w: %s", err, &log)
		}

		ready <- err
	}()

	return serverRun{cmd: cmd, database: filepath.Join(folder, "server.db"), ready: ready}
}

// journal is the file that SQLite keeps beside the database during a transaction.
func (s serverRun) journal() string { return s.database + "-journal" }

// kill sends SIGKILL, or what Windows has instead.
func (s serverRun) kill() {
	_ = s.cmd.Process.Kill()
	_ = s.cmd.Wait() // It reports the kill.
}

func (s serverRun) awaitDatabase(t *testing.T) {
	t.Helper()

	for !exists(s.database) {
		select {
		case err := <-s.ready:
			t.Fatalf("the server made no database: %v", err)
		case <-time.After(look):
		}
	}
}

// awaitTransaction returns once a transaction runs, or once the server listens.
func (s serverRun) awaitTransaction(t *testing.T) {
	t.Helper()

	for !exists(s.journal()) {
		select {
		case err := <-s.ready:
			if err != nil {
				t.Fatalf("the server ended before a transaction: %v", err)
			}

			return
		case <-time.After(look):
		}
	}
}

// migrating returns the time from the database's first moment to the end of its
// last transaction before the server listens.
func (s serverRun) migrating(t *testing.T) time.Duration {
	t.Helper()
	s.awaitDatabase(t)

	var last time.Duration

	for began := time.Now(); ; {
		if exists(s.journal()) {
			last = time.Since(began)
		}

		select {
		case err := <-s.ready:
			if err != nil {
				t.Fatal(err)
			}

			return last
		case <-time.After(look):
		}
	}
}

func exists(path string) bool {
	_, err := os.Stat(path) // #nosec G703 -- The test's own folder.

	return err == nil
}

// The first migration that names this deployment writes a random ID. A new database
// on the next start would give the server a different one.
func TestDefaultDatabase(t *testing.T) {
	t.Parallel()

	if isWindows || isDarwin {
		t.Skip("Linux state folder")
	}

	binary := testkit.Binary(t, os.Getenv("AFAKT_SERVER_TEST_BINARY"))
	home := shortFolder(t)
	state := filepath.Join(home, ".local", "state", "afakt")

	start := func() string {
		t.Helper()

		cmd := serverCommand(t.Context(), binary, home, "0")
		cmd.Env = []string{"HOME=" + home}
		server := runServer(t, cmd, state)

		defer server.kill()

		requireOK(t, <-server.ready)
		refused(t, binary, home, "server-already-running", state)

		// SQLite stores the ID as text. Read it without opening another connection.
		data, err := fs.ReadFile(os.DirFS(state), "server.db")
		requireOK(t, err)

		return string(regexp.MustCompile(`deployment_[0-9a-z]{26}`).Find(data))
	}

	first := start()
	if next := start(); first == "" || next != first {
		t.Errorf("deployment %q after SIGKILL, want %q", next, first)
	}
}

func refused(t *testing.T, binary, home string, reasons ...string) {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()

	cmd := serverCommand(ctx, binary, home, "0")
	cmd.Env = []string{"HOME=" + home}

	output, err := cmd.CombinedOutput()
	if ctx.Err() != nil || cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != 1 {
		t.Fatalf("want exit 1, got %v: %s", err, output)
	}

	for _, reason := range reasons {
		if !strings.Contains(string(output), reason) {
			t.Errorf("want %q in %s", reason, output)
		}
	}
}

func TestDatabaseFolder(t *testing.T) {
	t.Parallel()

	if isWindows || isDarwin {
		t.Skip("Linux state folder")
	}

	binary := testkit.Binary(t, os.Getenv("AFAKT_SERVER_TEST_BINARY"))
	home := shortFolder(t)
	refused(t, binary, "", "no folder for its database", "HOME", "AFAKT_STORAGE_ASSETS")

	parent := filepath.Join(home, ".local")
	requireOK(t, os.Mkdir(parent, 0o500))

	// A privileged user can write through mode 0500.
	if os.WriteFile(filepath.Join(parent, "probe"), nil, 0o600) != nil {
		refused(t, binary, home, "permission denied", home)
	}
}
