// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"errors"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/process"
	"go.tbhb.dev/afakt/internal/platform/testutil"
)

var _ error = (*exec.ExitError)(nil) // Tells errortype how os/exec uses it.

// processLimit is far more than the built program takes, for a busy machine.
const processLimit = 60 * time.Second

// startBuilt starts the built program's workload run against the server at socket. It
// returns what waits for its end.
func startBuilt(t *testing.T, socket string, stdout, stderr *os.File) (*os.Process, func() int) {
	t.Helper()

	binary := testutil.Binary(t, os.Getenv("AFAKT_NEXT_TEST_BIN"))

	// Not exec.Command, which the linter refuses for a path in a variable.
	cmd := new(exec.Cmd)
	cmd.Path = binary
	cmd.Args = []string{
		binary, socketOption, socket, workloadWord, "run", "--image", e2eImage, "--", "agent",
	}
	cmd.Env = []string{"HOME=" + filepath.Dir(socket)}
	cmd.Stdout, cmd.Stderr = stdout, stderr
	process.Interruptible(cmd)

	err := cmd.Start()
	if err != nil {
		t.Fatal(err)
	}

	limit := time.AfterFunc(processLimit, func() { _ = cmd.Process.Kill() })

	return cmd.Process, func() int {
		defer limit.Stop()

		err := cmd.Wait()
		if _, exited := errors.AsType[*exec.ExitError](err); err != nil && !exited {
			t.Error(err)
		}

		return cmd.ProcessState.ExitCode() // -1 if a signal ended it.
	}
}

// closedPipe returns the writing end of a pipe whose reader has gone.
func closedPipe(t *testing.T) *os.File {
	t.Helper()

	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}

	err = reader.Close()
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = writer.Close() })

	return writer
}

func collect(t *testing.T) (*os.File, func() string) {
	t.Helper()

	file, err := os.CreateTemp(t.TempDir(), "stderr")
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = file.Close() })

	return file, func() string {
		written, err := os.ReadFile(file.Name())
		if err != nil {
			t.Fatal(err)
		}

		return string(written)
	}
}

// A reader that goes away, such as head, doesn't end the program before it asks the
// server to stop the workload.
func TestClosedOutputStopsWorkload(t *testing.T) {
	t.Parallel()
	skipWhileCallersAreRefused(t)

	for name, both := range map[string]bool{"standard output": false, "both streams": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			standIn, socket := startStandIn(t)
			stderr, read := collect(t)
			stdout := closedPipe(t)

			if both {
				stderr = stdout
			}

			// What the system says of a write to a pipe whose reader has gone.
			_, gone := closedPipe(t).WriteString("probe")

			_, wait := startBuilt(t, socket, stdout, stderr)
			status := wait()

			standIn.mu.Lock()
			defer standIn.mu.Unlock()

			stopped := slices.ContainsFunc(standIn.requests, func(request recordedRequest) bool {
				return request.method == http.MethodPost && strings.HasSuffix(request.path, "/stop")
			})
			if status != 125 || !stopped {
				t.Errorf("exit %d, stop request %t", status, stopped)
			}

			if !both && !strings.Contains(read(), errors.Unwrap(gone).Error()) {
				t.Errorf("stderr %q", read())
			}
		})
	}
}

// Ctrl-C while the create request waits for its answer says that the workload may exist.
func TestInterruptedCreate(t *testing.T) {
	t.Parallel()
	skipWhileCallersAreRefused(t)

	arrived := make(chan struct{})
	hang := func(_ http.ResponseWriter, request *http.Request) {
		// The server sees that the client has gone only after it has read the body.
		_, _ = io.Copy(io.Discard, request.Body)

		close(arrived)
		<-request.Context().Done()
	}
	socket := serve(t, shortName, http.HandlerFunc(hang))
	stderr, read := collect(t)

	child, wait := startBuilt(t, socket, stderr, stderr)

	select {
	case <-arrived:
	case <-time.After(processLimit):
		t.Fatal("no create request arrived")
	}

	err := process.Interrupt(t.Context(), child)
	if err != nil {
		t.Fatal(err)
	}

	const want = "error: interrupted: the server may have created the workload; " +
		"check afakt-next workload list\n"

	if status := wait(); status != 2 || read() != want {
		t.Errorf("exit %d, output %q", status, read())
	}
}
