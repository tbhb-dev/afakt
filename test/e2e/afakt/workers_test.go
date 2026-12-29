// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afakt_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/support/testkit"
)

// listed is what this test reads of a worker in the list.
type listed struct {
	ID     string            `json:"id"`
	Name   string            `json:"name"`
	Labels map[string]string `json:"labels"`
	Status json.RawMessage   `json:"status"` // It changes with each report's time.
}

// ready returns the status of the worker's one condition.
func (w listed) ready() string {
	var status struct {
		Conditions []struct {
			Status string `json:"status"`
		} `json:"conditions"`
	}

	if json.Unmarshal(w.Status, &status) != nil {
		return ""
	}

	for _, condition := range status.Conditions {
		return condition.Status
	}

	return ""
}

// workerSetup is a real server, and what a real worker and command need to reach it.
type workerSetup struct {
	folder, afakt, config string
	server                testkit.ServiceLog
}

// startWithSocket runs a server with the API's socket in a short folder, which it shares
// with its workers through AFAKT_STORAGE_ASSETS.
func startWithSocket(ctx context.Context, t *testing.T) workerSetup {
	t.Helper()

	var setup workerSetup

	setup.folder = shortFolder(t)
	setup.afakt = testkit.Binary(t, os.Getenv("AFAKT_TEST_BINARY"))
	setup.config = filepath.Join(setup.folder, "afakt.toml")

	err := os.WriteFile(setup.config,
		[]byte("[server]\nsocket = '"+filepath.Join(setup.folder, "api.sock")+"'\n"), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	program := testkit.Binary(t, os.Getenv("AFAKT_SERVER_TEST_BINARY"))
	server := serverCommand(ctx, program, setup.folder, "0")
	server.Env = append(server.Env, "AFAKT_CONFIG="+setup.config)
	setup.server, _ = startService(t, server, io.Discard)

	return setup
}

// startWorker runs a named worker until the test ends, or until the returned function
// kills it.
func (s workerSetup) startWorker(ctx context.Context, t *testing.T, name string) func() {
	t.Helper()

	program := testkit.Binary(t, os.Getenv("AFAKT_WORKER_TEST_BINARY"))
	worker := serverCommand(ctx, program, s.folder, "0", "--name="+name,
		"--temporal-address="+s.server.Temporal, "--temporal-namespace="+s.server.Namespace)
	_, ended := startService(t, worker, io.Discard)

	return func() {
		err := worker.Cancel()
		if err != nil {
			t.Error(err)
		}

		err = <-ended // The log ends with the worker.
		if err != nil {
			t.Error(err)
		}

		err = worker.Wait()
		if err == nil {
			t.Error("the worker ended before the kill")
		}
	}
}

// afaktOK runs a command that has to succeed, and returns what it wrote.
func (s workerSetup) afaktOK(t *testing.T, args ...string) string {
	t.Helper()

	status, output := s.command(t, args...)
	if status != 0 {
		t.Fatalf("afakt %q: %d %s", args, status, output)
	}

	return output
}

// restart kills a worker, starts it again, and returns it as the list has it after a
// report of the new run.
func (s workerSetup) restart(
	ctx context.Context, t *testing.T, name string, stop func(),
) listed {
	t.Helper()

	stop()

	before := s.awaitWorker(ctx, t, name, anyWorker)
	s.startWorker(ctx, t, name)

	return s.awaitWorker(ctx, t, name, func(found listed) bool {
		return !bytes.Equal(found.Status, before.Status)
	})
}

// command runs afakt as a person on the server's computer does, and returns its status
// and both outputs as one text.
func (s workerSetup) command(t *testing.T, args ...string) (int, string) {
	t.Helper()

	// Not exec.Command, which the linter refuses for a path in a variable.
	cmd := new(exec.Cmd)

	cmd.Path, cmd.Args = s.afakt, append([]string{s.afakt}, args...)
	cmd.Env = []string{"AFAKT_CONFIG=" + s.config, "HOME=" + s.folder}

	output, err := cmd.CombinedOutput()
	if cmd.ProcessState == nil {
		t.Fatal(err)

		return 0, "" // for nilaway, which doesn't see that Fatal ends the test
	}

	return cmd.ProcessState.ExitCode(), string(output)
}

// awaitWorker lists the workers until ok says so, and returns the one with this name.
func (s workerSetup) awaitWorker(
	ctx context.Context, t *testing.T, name string, match func(listed) bool,
) listed {
	t.Helper()

	for {
		status, output := s.command(t, "worker", "list", "--json")

		var list struct {
			Workers []listed `json:"workers"`
		}

		err := json.Unmarshal([]byte(output), &list)
		if status != 0 || err != nil {
			t.Fatalf("afakt worker list: %d %s %v", status, output, err)
		}

		for _, worker := range list.Workers {
			if worker.Name == name && match(worker) {
				return worker
			}
		}

		select {
		case <-ctx.Done():
			t.Fatalf("no worker %s in time: %s", name, output)
		case <-time.After(100 * time.Millisecond):
		}
	}
}

func anyWorker(listed) bool { return true }

// A named worker shows up in the list after it starts, on a Mac and on Linux.
func TestWorkerList(t *testing.T) {
	t.Parallel()

	if isWindows {
		t.Skip("Windows has no named worker.")
	}

	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	t.Cleanup(cancel) // Ends the programs first.

	setup := startWithSocket(ctx, t)
	setup.startWorker(ctx, t, "alpha")

	found := setup.awaitWorker(ctx, t, "alpha", anyWorker)

	want, ready := "false (TakesNoLaunchesYet)", "false"
	if isDarwin {
		want, ready = "true", "true"
	}

	if got := found.ready(); got != ready {
		t.Errorf("ready = %s, want %s: %+v", got, ready, found)
	}

	status, table := setup.command(t, "worker", "list")
	if status != 0 || !strings.Contains(table, "LAST REPORT") ||
		!strings.Contains(table, "alpha") || !strings.Contains(table, want) {
		t.Errorf("table: %d %s", status, table)
	}
}

// The labels and the cordon of a person show in the list, also after a restart of the
// worker.
func TestWorkerLabel(t *testing.T) {
	t.Parallel()

	if isWindows {
		t.Skip("Windows has no named worker.")
	}

	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	t.Cleanup(cancel) // Ends the programs first.

	setup := startWithSocket(ctx, t)
	stop := setup.startWorker(ctx, t, "alpha")
	first := setup.awaitWorker(ctx, t, "alpha", anyWorker)

	setup.afaktOK(t, "worker", "label", "alpha", "network=home", "room=study")
	setup.afaktOK(t, "worker", "label", "alpha", "room-", "floor=")

	want := maps.Clone(first.Labels)
	want["network"], want["floor"] = "home", ""

	if table := setup.afaktOK(t, "worker", "list"); !strings.Contains(table, "network=home") ||
		strings.Contains(table, "room=") {
		t.Errorf("table: %s", table)
	}

	setup.afaktOK(t, "worker", "cordon", "alpha")
	setup.wantCordoned(t)

	found := setup.restart(ctx, t, "alpha", stop)
	if found.ID != first.ID || !maps.Equal(found.Labels, want) {
		t.Errorf("after a restart: %+v, want %v", found, want)
	}

	setup.wantCordoned(t)
	setup.afaktOK(t, "worker", "uncordon", "alpha")

	if table := setup.afaktOK(t, "worker", "list"); strings.Contains(table, "cordoned") {
		t.Errorf("after uncordon: %s", table)
	}
}

// wantCordoned fails the test unless the list shows a closed worker.
func (s workerSetup) wantCordoned(t *testing.T) {
	t.Helper()

	if table := s.afaktOK(t, "worker", "list"); !strings.Contains(table, "cordoned") {
		t.Errorf("table without a cordon: %s", table)
	}
}

// Liveness: a running worker that a person removes comes back under its name with
// another ID. --dry-run changes nothing before that.
func TestWorkerRemove(t *testing.T) {
	t.Parallel()

	if isWindows {
		t.Skip("Windows has no named worker.")
	}

	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	t.Cleanup(cancel) // Ends the programs first.

	setup := startWithSocket(ctx, t)
	setup.startWorker(ctx, t, "alpha")

	first := setup.awaitWorker(ctx, t, "alpha", anyWorker)
	setup.afaktOK(t, "worker", "label", "alpha", "network=home")

	for _, args := range []string{"alpha --dry-run", "alpha"} {
		status, output := setup.command(t, append([]string{"worker", "remove"},
			strings.Fields(args)...)...)
		if status != 0 || !strings.Contains(output, first.ID) {
			t.Fatalf("remove %s: %d %s", args, status, output)
		}
	}

	again := setup.awaitWorker(ctx, t, "alpha", func(found listed) bool {
		return found.ID != first.ID
	})
	// It has its own three labels, and not the one that a person gave.
	if !maps.Equal(again.Labels, first.Labels) || len(again.Labels) != 3 {
		t.Errorf("labels after a removal: %v, want %v", again.Labels, first.Labels)
	}

	status, output := setup.command(t, "worker", "remove", "gone")
	if status != 1 || !strings.Contains(output, "worker-not-found") {
		t.Errorf("an unknown name: %d %s", status, output)
	}
}
