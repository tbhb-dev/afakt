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
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

var _ error = (*exec.ExitError)(nil) // Tells errortype how os/exec uses it.

// processLimit is far more than the built program takes, for a busy machine.
const processLimit = 60 * time.Second

// startBuilt starts the built program's workload run against the server at socket. It
// returns what waits for its end.
func startBuilt(t *testing.T, socket string, stdout, stderr *os.File) (*os.Process, func() int) {
	t.Helper()

	binary, err := filepath.Abs(os.Getenv("AFAKT_NEXT_TEST_BIN"))
	if err != nil {
		t.Fatal(err)
	}

	// Not exec.Command, which the linter refuses for a path in a variable.
	cmd := new(exec.Cmd)
	cmd.Path = binary
	cmd.Args = []string{
		binary, socketOption, socket, workloadWord, "run", "--image", e2eImage, "--", "agent",
	}
	cmd.Env = []string{"HOME=" + filepath.Dir(socket)}
	cmd.Stdout, cmd.Stderr = stdout, stderr

	err = cmd.Start()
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

	for name, both := range map[string]bool{"standard output": false, "both streams": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			standIn, socket := startStandIn(t)
			stderr, read := collect(t)
			stdout := closedPipe(t)

			if both {
				stderr = stdout
			}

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

			if !both && !strings.Contains(read(), "broken pipe") {
				t.Errorf("stderr %q", read())
			}
		})
	}
}

// Ctrl-C while the create request waits for its answer says that the workload may exist.
func TestInterruptedCreate(t *testing.T) {
	t.Parallel()

	arrived := make(chan struct{})
	hang := func(_ http.ResponseWriter, request *http.Request) {
		// The server sees that the client has gone only after it has read the body.
		_, _ = io.Copy(io.Discard, request.Body)

		close(arrived)
		<-request.Context().Done()
	}
	socket := serve(t, shortName, http.HandlerFunc(hang))
	stderr, read := collect(t)

	process, wait := startBuilt(t, socket, stderr, stderr)

	select {
	case <-arrived:
	case <-time.After(processLimit):
		t.Fatal("no create request arrived")
	}

	err := process.Signal(os.Interrupt)
	if err != nil {
		t.Fatal(err)
	}

	const want = "error: interrupted: the server may have created the workload; " +
		"check afakt-next workload list\n"

	if status := wait(); status != 2 || read() != want {
		t.Errorf("exit %d, output %q", status, read())
	}
}

// runningWorkload stands in for a server with a workload whose command runs on, and
// writes more than a pipe holds. It keeps the body of each stop.
type runningWorkload struct {
	mu     sync.Mutex
	stops  []string
	reads  chan struct{}
	served *standInServer
}

func (w *runningWorkload) ServeHTTP(writer http.ResponseWriter, request *http.Request) {
	switch {
	case strings.HasSuffix(request.URL.Path, "/stop"):
		body, _ := io.ReadAll(request.Body)

		w.mu.Lock()
		w.stops = append(w.stops, string(body))
		w.mu.Unlock()

		writeJSONResp(writer, http.StatusOK, map[string]any{})
	case strings.HasSuffix(request.URL.Path, "/output/Stdout"):
		offset, _ := strconv.ParseInt(request.URL.Query().Get("offset"), 10, 64)
		chunk := strings.Repeat("x", 1<<16)
		writeChunk(writer, chunk, offset+int64(len(chunk)), "Open")

		select {
		case w.reads <- struct{}{}:
		default:
		}
	case strings.HasSuffix(request.URL.Path, "/output/Stderr"):
		writeChunk(writer, "", 0, "Open")
	default:
		w.served.ServeHTTP(writer, request)
	}
}

func (w *runningWorkload) asked() []string {
	w.mu.Lock()
	defer w.mu.Unlock()

	return slices.Clone(w.stops)
}

// Ctrl-C and SIGTERM to the program reach the server as INT and TERM, also while
// nobody reads its output. A second signal ends the program at once with status 2.
func TestSignalsStopWorkload(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		signal os.Signal
		asks   string
	}{
		"Ctrl-C":  {os.Interrupt, `"signal":"INT"`},
		"SIGTERM": {syscall.SIGTERM, `"signal":"TERM"`},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			checkSignalsStop(t, test.signal, test.asks)
		})
	}
}

// checkSignalsStop sends signal twice to the program while its output is unread.
func checkSignalsStop(t *testing.T, signal os.Signal, asks string) {
	t.Helper()

	server := &runningWorkload{
		mu: sync.Mutex{}, stops: nil, reads: make(chan struct{}, 1), served: new(standInServer),
	}
	socket := serve(t, shortName, server)

	unread, stdout, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = unread.Close() })
	t.Cleanup(func() { _ = stdout.Close() })

	stderr, read := collect(t)
	process, wait := startBuilt(t, socket, stdout, stderr)

	arrived(t, server.reads)

	err = process.Signal(signal)
	if err != nil {
		t.Fatal(err)
	}

	eventually(t, func() bool { return len(server.asked()) == 1 })

	began := time.Now()

	err = process.Signal(signal)
	if err != nil {
		t.Fatal(err)
	}

	status := wait()
	asked := server.asked()

	if status != 2 || time.Since(began) > 5*time.Second || len(asked) != 2 ||
		!strings.Contains(asked[0], asks) ||
		!strings.Contains(asked[0], `"terminationGrace":"10s"`) ||
		!strings.Contains(asked[1], `"terminationGrace":"0s"`) {
		t.Errorf("exit %d after %s, stops %q, stderr %q", status, time.Since(began), asked, read())
	}
}

func arrived(t *testing.T, ready <-chan struct{}) {
	t.Helper()

	select {
	case <-ready:
	case <-time.After(processLimit):
		t.Fatal("no request arrived")
	}
}

func eventually(t *testing.T, done func() bool) {
	t.Helper()

	for deadline := time.Now().Add(processLimit); !done(); {
		if time.Now().After(deadline) {
			t.Fatal("it never happened")
		}

		time.Sleep(time.Millisecond)
	}
}
