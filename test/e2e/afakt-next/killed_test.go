// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktnext_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads/workloadstest"
	"go.tbhb.dev/afakt/internal/platform/testutil"
)

// The test kills first starts and spreads the first migrationKills of them
// over the time that the migrations take. The others come later in the start. On
// a busy machine, all of them can miss a transaction. Up to mostKills, more kills
// then follow, each as soon as a transaction runs, until one interrupts it.
const kills, migrationKills, mostKills = 12, 10, 60

// look separates two looks at the server's files.
const look = 100 * time.Microsecond

func TestKilledFirstStart(t *testing.T) {
	t.Parallel()

	binary := testutil.Binary(t, os.Getenv("AFAKT_SERVER_NEXT_TEST_BINARY"))
	root := workloadstest.Folder(t)
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)

	defer cancel()

	// A slow machine migrates for longer, so a whole start sets the moments.
	server := startServer(ctx, t, binary, filepath.Join(root, "whole"))
	migrating := server.migrating(t)
	server.kill()

	interrupted, number := 0, 0

	for ; number < kills || interrupted == 0 && number < mostKills; number++ {
		folder := filepath.Join(root, strconv.Itoa(number))

		server = startServer(ctx, t, binary, folder)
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

		server = startServer(ctx, t, binary, folder)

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

type serverRun struct {
	database string
	ready    <-chan error // Gets nil once the server listens.
	kill     func()
}

func startServer(ctx context.Context, t *testing.T, binary, folder string) serverRun {
	t.Helper()

	cmd := serverCommand(ctx, binary, folder, anyAddress)

	return runServer(t, cmd, folder)
}

// anyAddress lets the server's health listener take any free port.
const anyAddress = "127.0.0.1:0"

// serverCommand returns the command that starts the server with its files in folder,
// and with its health listener at address.
func serverCommand(ctx context.Context, binary, folder, address string) *exec.Cmd {
	args := []string{"--data-dir=" + folder, "--health-address=" + address}
	// #nosec G204 G702 -- Bazel supplies the server used for the startup tests.
	cmd := exec.CommandContext(ctx, binary, args...)
	cmd.Env = []string{"HOME=" + folder, "AFAKT_NEXT_CONFIG=" + os.DevNull}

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
	drained := make(chan struct{})

	go func() {
		defer close(drained)

		_, ended, err := testutil.AwaitTCP(logs)
		ready <- err

		if ended == nil {
			return
		}

		err = <-ended
		if err != nil {
			t.Errorf("read server log: %v", err)
		}
	}()

	kill := sync.OnceFunc(func() {
		_ = cmd.Process.Kill()

		<-drained

		_ = cmd.Wait() // It reports the kill.
	})
	t.Cleanup(kill)

	return serverRun{database: filepath.Join(folder, "server.db"), ready: ready, kill: kill}
}

// journal is the file that SQLite keeps beside the database during a transaction.
func (s serverRun) journal() string { return s.database + "-journal" }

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

// A server that can't make its data folder says why, and names the folder.
func TestDatabaseFolder(t *testing.T) {
	t.Parallel()

	binary := testutil.Binary(t, os.Getenv("AFAKT_SERVER_NEXT_TEST_BINARY"))
	// Its path is short, because the server checks its sockets' paths first.
	parent := workloadstest.Folder(t)

	err := os.Mkdir(parent, 0o500)
	if err != nil {
		t.Fatal(err)
	}

	// A privileged user can write through mode 0500.
	if os.WriteFile(filepath.Join(parent, "probe"), nil, 0o600) == nil {
		t.Skip("the test can write to the read-only parent folder")
	}

	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()

	cmd := serverCommand(ctx, binary, filepath.Join(parent, "data"), anyAddress)

	output, err := cmd.CombinedOutput()
	if ctx.Err() != nil || cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != 1 {
		t.Fatalf("want exit 1, got %v: %s", err, output)
	}

	for _, reason := range []string{"permission denied", parent} {
		if !strings.Contains(string(output), reason) {
			t.Errorf("want %q in %s", reason, output)
		}
	}
}
