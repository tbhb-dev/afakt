// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/platform/database/databasetest"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/callerstest"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/process"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/process/processtest"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/shortfolder/shortfoldertest"
	"go.tbhb.dev/afakt/internal/platform/testutil"
	systemapi "go.tbhb.dev/afakt/sdk/go/system"
)

const (
	testAPI = "http://unix"
	// Far more than a start or a stop takes, for a busy machine.
	processLimit = 60 * time.Second
)

// The built program answers on its socket, stops with status 0, and starts again on the
// same folder.
func TestProgramStartsStopsAndStartsAgain(t *testing.T) {
	t.Setenv("TMPDIR", "/tmp") // Unix sockets need a short path even under Bazel.

	binary := testutil.Binary(t, os.Getenv("AFAKT_SERVER_NEXT_TEST_BIN"))

	dir := shortfoldertest.Data(t)

	for _, logName := range []string{"first.log", "restart.log"} {
		stop := startProcess(t, dir, binary, logName, os.DevNull)
		assertPrivatePaths(
			t, dir, filepath.Join(dir, apiSocketFile), filepath.Join(dir, linkSocketFile),
		)
		stop()
	}

	for _, name := range []string{"server.db", filepath.Join(temporalDirName, "builtin-temporal.db")} {
		info, err := os.Stat(filepath.Join(dir, name))
		if err != nil || info.Size() == 0 {
			t.Errorf("stat %s: %v, %v", name, info, err)
		}
	}
}

// runProgram runs the program on dir with the configuration file configFile, and with its
// output in the file logName of dir.
func runProgram(t *testing.T, dir, binary, logName, configFile string) *exec.Cmd {
	t.Helper()

	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}

	log, err := root.Create(logName)
	if err != nil {
		t.Fatal(errors.Join(err, root.Close()))
	}

	// Not exec.Command, which the linter refuses for a path in a variable.
	cmd := new(exec.Cmd)
	cmd.Path = binary
	cmd.Args = []string{binary, "--data-dir=" + dir, testHealthFlag}
	cmd.Env = []string{"HOME=" + dir, configEnv + "=" + configFile}
	cmd.Stdout, cmd.Stderr = log, log
	process.Interruptible(cmd)

	err = errors.Join(cmd.Start(), log.Close(), root.Close())
	if err != nil {
		t.Fatalf("start server: %v", err)
	}

	return cmd
}

// A killed server leaves its sockets behind, and the next one still starts.
func TestProgramStartsAfterKill(t *testing.T) {
	t.Setenv("TMPDIR", "/tmp") // Unix sockets need a short path even under Bazel.

	binary := testutil.Binary(t, os.Getenv("AFAKT_SERVER_NEXT_TEST_BIN"))

	dir := shortfoldertest.Data(t)
	cmd, finished, _ := launchProcess(t, dir, binary, "killed.log", os.DevNull)

	// A fresh database passes the health check too, so only a row written before the kill
	// shows that the next server has the same one.
	database := filepath.Join(dir, "server.db") + "?_pragma=busy_timeout(5000)"
	writer := databasetest.OpenSQL(t, "sqlite", database)

	_, err := writer.ExecContext(t.Context(), `CREATE TABLE written_before_kill AS SELECT 1 AS id`)
	if err != nil {
		t.Fatalf("write a row: %v", err)
	}

	// The server still has the database open, so this leaves the row in the log beside it.
	err = writer.Close()
	if err != nil {
		t.Fatal(err)
	}

	err = cmd.Process.Kill()
	if err != nil {
		t.Fatal(err)
	}

	<-finished

	for _, socket := range []string{apiSocketFile, linkSocketFile} {
		_, err = os.Lstat(filepath.Join(dir, socket))
		if err != nil {
			t.Fatalf("the killed server left no socket: %v", err)
		}
	}

	stop := startProcess(t, dir, binary, "after.log", os.DevNull)

	var rows int

	err = databasetest.OpenSQL(t, "sqlite", database).QueryRowContext(
		t.Context(), `SELECT count(*) FROM written_before_kill`,
	).Scan(&rows)
	if err != nil || rows != 1 {
		t.Errorf("rows written before the kill: %d, %v", rows, err)
	}

	stop()
}

// launchProcess starts the program on dir and waits until it's ready. The channel closes
// when the program ends, and the error then says how.
func launchProcess(
	t *testing.T, dir, binary, logName, configFile string,
) (*exec.Cmd, <-chan struct{}, *error) {
	t.Helper()

	cmd := runProgram(t, dir, binary, logName, configFile)
	finished := make(chan struct{})

	var exitErr error

	go func() {
		exitErr = cmd.Wait()

		close(finished)
	}()

	t.Cleanup(func() {
		select {
		case <-finished:
		default:
			_ = cmd.Process.Kill()

			<-finished
		}
	})

	// A new client for each process, so that no connection to the one before is left.
	transport := unixClient(filepath.Join(dir, apiSocketFile))
	awaitProcess(t, transport, cmd.Process.Pid, finished)
	transport.CloseIdleConnections()

	return cmd, finished, &exitErr
}

// startProcess starts the program on dir, waits until it's ready, and returns what stops it.
func startProcess(t *testing.T, dir, binary, logName, configFile string) func() {
	t.Helper()

	cmd, finished, exitErr := launchProcess(t, dir, binary, logName, configFile)

	return func() {
		t.Helper()

		processtest.Stop(t, cmd.Process)

		select {
		case <-finished:
			if *exitErr != nil {
				t.Fatalf("server exit: %v", *exitErr)
			}
		case <-time.After(processLimit):
			t.Fatalf("server failed to stop within %v", processLimit)
		}
	}
}

// awaitProcess waits until the server says on its socket that it's healthy, and then
// checks its status.
func awaitProcess(
	t *testing.T, transport systemapi.HttpRequestDoer, pid int, finished <-chan struct{},
) {
	t.Helper()

	system, err := systemapi.NewClientWithResponses(testAPI, systemapi.WithHTTPClient(transport))
	if err != nil || system == nil {
		t.Fatal(err)

		return
	}

	ctx, cancel := context.WithTimeout(t.Context(), processLimit)
	defer cancel()

	awaitHealthy(ctx, t, system, finished)

	if !callerstest.Named {
		return // tbhb-dev/afakt#2500: the status is a protected route.
	}

	status, err := system.GetStatusWithResponse(ctx)
	if err != nil || status == nil || status.JSON200 == nil {
		t.Fatalf("read server status: %v", err)

		return
	}

	if status.JSON200.Pid != pid || status.JSON200.Requests != 0 || status.JSON200.Version == "" {
		t.Fatalf("server status = %+v, want pid %d and no running requests", status.JSON200, pid)
	}
}

// awaitHealthy waits until the server says that it's healthy.
func awaitHealthy(
	ctx context.Context,
	t *testing.T,
	system *systemapi.ClientWithResponses,
	finished <-chan struct{},
) {
	t.Helper()

	ticker := time.NewTicker(25 * time.Millisecond)
	defer ticker.Stop()

	for {
		health, _ := system.GetHealthWithResponse(ctx) // The socket may not be listening yet.
		if health != nil && health.JSON200 != nil &&
			health.JSON200.Status == systemapi.HealthStatusOk {
			return
		}

		select {
		case <-ticker.C:
		case <-finished:
			t.Fatal("server exited before readiness")
		case <-ctx.Done():
			t.Fatal("server failed to become ready")
		}
	}
}
