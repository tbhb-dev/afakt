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
	"sync"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/process"
	"go.tbhb.dev/afakt/internal/platform/testutil"
)

var _ error = (*exec.ExitError)(nil) // Tells errortype how os/exec uses it.

const (
	// processLimit is far more than the built program takes, for a busy machine.
	processLimit = 60 * time.Second
	// secondInterrupt is how long the built program has to end after one Ctrl-C before
	// it gets another.
	secondInterrupt = 5 * time.Second
)

// startBuilt starts the built program's workload create or run, as verb says, against the
// server at socket. It returns what waits for its end.
func startBuilt(
	t *testing.T, socket, verb string, stdout, stderr *os.File,
) (*os.Process, func() int) {
	t.Helper()

	binary := testutil.Binary(t, os.Getenv("AF_NEXT_TEST_BIN"))

	// Not exec.Command, which the linter refuses for a path in a variable.
	cmd := new(exec.Cmd)
	cmd.Path = binary
	cmd.Args = []string{
		binary, socketOption, socket, workloadWord, verb, "--image", e2eImage, "--", "/agent",
	}
	cmd.Env = []string{"HOME=" + filepath.Dir(socket)}
	cmd.Stdout, cmd.Stderr = stdout, stderr
	process.Interruptible(cmd)

	err := cmd.Start()
	if err != nil {
		t.Fatal(err)
	}

	limit := time.AfterFunc(processLimit, func() { _ = cmd.Process.Kill() })

	wait := sync.OnceValue(func() int {
		defer limit.Stop()

		err := cmd.Wait()
		if _, exited := errors.AsType[*exec.ExitError](err); err != nil && !exited {
			t.Error(err)
		}

		return cmd.ProcessState.ExitCode() // -1 if a signal ended it.
	})

	// For a test that fails before it waits.
	t.Cleanup(func() {
		_ = cmd.Process.Kill() // Fails after a wait, with nothing left to end.

		wait()
	})

	return cmd.Process, wait
}

// interrupt presses Ctrl-C, and returns the status that the program ends with. A program
// that goes on gets a second Ctrl-C.
//
// One ends the program today. Step 5 of RFC 0003 and the requirement
// run-interrupted-start replace that: run then waits for the server until the second.
func interrupt(t *testing.T, child *os.Process, wait func() int) int {
	t.Helper()

	err := process.Interrupt(t.Context(), child)
	if err != nil {
		t.Fatal(err)
	}

	ended := make(chan int, 1)

	go func() { ended <- wait() }()

	select {
	case status := <-ended:
		return status
	case <-time.After(secondInterrupt):
		// An error means that the program has just ended.
		_ = process.Interrupt(t.Context(), child)

		return <-ended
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

	file, err := os.CreateTemp(t.TempDir(), "stream")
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
	// Make the pipe and write to it before t.Parallel. Beside other tests, a child that
	// starts can hold the reader for a moment, so that writes succeed. The SIGPIPE of the
	// write here can also end this process as a run in it starts to ignore the signal.
	closed := closedPipe(t)
	// What the system says of a write to a pipe whose reader has gone.
	_, gone := closed.WriteString("probe")

	t.Parallel()
	skipWhileCallersAreRefused(t)

	for name, both := range map[string]bool{"standard output": false, "both streams": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			standIn, socket := startStandIn(t)
			stderr, read := collect(t)
			stdout := closed

			if both {
				stderr = stdout
			}

			_, wait := startBuilt(t, socket, "run", stdout, stderr)
			status := wait()

			standIn.mu.Lock()
			defer standIn.mu.Unlock()

			stopped := slices.Contains(standIn.requests, recordedRequest{
				method: http.MethodPost,
				path: "/api/v1/workloads/" + e2eWorkloadID +
					"/instances/" + e2eInstanceID + "/stop",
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

// Ctrl-C while the create request waits for its answer ends the program, which says that
// the workload may exist.
func TestInterruptedCreate(t *testing.T) {
	t.Parallel()
	skipWhileCallersAreRefused(t)

	for verb, want := range map[string]string{
		// workload create has only the client's words for a lost answer.
		createWord: "the server may have done what the request asks",
		"run":      "the server may have created the workload; check af-next workload list",
	} {
		t.Run(verb, func(t *testing.T) {
			t.Parallel()

			arrived := make(chan struct{})
			hang := func(_ http.ResponseWriter, request *http.Request) {
				// The server sees that the client has gone only after it has read the body.
				_, _ = io.Copy(io.Discard, request.Body)

				close(arrived)
				<-request.Context().Done()
				// Nobody reads an answer, and the SIGPIPE of its write can end this process
				// as a run in it starts to ignore it.
				panic(http.ErrAbortHandler)
			}
			routes := http.NewServeMux()
			routes.HandleFunc("POST /api/v1/workloads", hang)
			socket := serve(t, routes)
			stdout, readOut := collect(t)
			stderr, readErr := collect(t)

			child, wait := startBuilt(t, socket, verb, stdout, stderr)

			select {
			case <-arrived:
			case <-time.After(processLimit):
				t.Fatal("no create request arrived")
			}

			status := interrupt(t, child, wait)
			out, said := readOut(), readErr()

			if status != 2 || out != "" ||
				!strings.HasPrefix(said, "error: interrupted: ") || !strings.Contains(said, want) {
				t.Errorf("exit %d, stdout %q, stderr %q", status, out, said)
			}
		})
	}
}
