// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afakt_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"syscall"
	"testing"

	"go.tbhb.dev/afakt/internal/support/testkit"
)

// workerEntry is a line of a worker's log.
type workerEntry struct {
	Message string `json:"msg"`
	Service string `json:"service"`
	Source  string `json:"source"`
	Worker  string `json:"worker"`
}

// By default, Temporal's library writes its log as text to standard output. Only
// the whole program shows that nothing goes there.
func TestNamedWorkerLog(t *testing.T) {
	t.Parallel()

	if !isDarwin {
		t.Skip("Only a named worker on a Mac polls Temporal.")
	}

	folder := shortFolder(t)
	program := testkit.Binary(t, os.Getenv("AFAKT_SERVER_TEST_BINARY"))
	temporal, _ := startService(t, serverCommand(t.Context(), program, folder, "0"), io.Discard)

	program = testkit.Binary(t, os.Getenv("AFAKT_WORKER_TEST_BINARY"))
	worker := serverCommand(t.Context(), program, folder, "0", "--name=alpha",
		"--temporal-address="+temporal.Temporal, "--temporal-namespace="+temporal.Namespace)

	var out, log bytes.Buffer

	worker.Stdout = &out
	_, ended := startService(t, worker, &log)

	err := errors.Join(worker.Process.Signal(syscall.SIGTERM), <-ended, worker.Wait())
	if err != nil || out.Len() != 0 {
		t.Fatalf("worker: %v, standard output: %q", err, &out)
	}

	seen := make(map[workerEntry]bool)

	for decoder := json.NewDecoder(&log); err == nil; {
		var entry workerEntry

		err = decoder.Decode(&entry)
		seen[entry] = true
	}

	if !errors.Is(err, io.EOF) {
		t.Errorf("a line isn't JSON: %v", err)
	}

	// Only the library writes these two.
	for _, message := range []string{"Started Worker", "Stopped Worker"} {
		if !seen[workerEntry{message, "worker", "--port", "alpha"}] {
			t.Errorf("no %q with the worker's fields in %+v", message, seen)
		}
	}
}

// startService starts cmd and returns once it listens. Its log goes to log until
// the channel gets a result.
func startService(
	t *testing.T, cmd *exec.Cmd, log io.Writer,
) (testkit.ServiceLog, <-chan error) {
	t.Helper()

	logs, err := cmd.StderrPipe()
	if err != nil {
		t.Fatal(err)
	}

	err = cmd.Start()
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait() // It reports the kill, or that the test has waited.
	})

	entry, ended, err := testkit.AwaitTCP(io.TeeReader(logs, log))
	if err != nil {
		t.Fatal(err)
	}

	return entry, ended
}
