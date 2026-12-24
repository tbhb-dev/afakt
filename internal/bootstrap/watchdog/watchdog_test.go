// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package watchdog_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/bootstrap/watchdog"
)

const service = "--service=afakt"

func health(pid int) string { return fmt.Sprintf(`{"status":"ok","pid":%d}`, pid) }

// serve answers /healthz as told, and everything else like a healthy server.
func serve(t *testing.T, status int, body string) *httptest.Server {
	t.Helper()

	mux := http.NewServeMux()
	mux.HandleFunc("/", func(writer http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(writer, health(os.Getpid()))
	})
	mux.HandleFunc("GET /healthz", func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Location", "/elsewhere")
		writer.WriteHeader(status)
		_, _ = io.WriteString(writer, body)
	})

	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)

	return server
}

// check runs the watchdog once, and returns its log.
func check(ctx context.Context, server *httptest.Server, folder string) (string, error) {
	var log strings.Builder

	err := watchdog.Run(ctx, []string{
		service, "--folder", folder, "--address", server.Listener.Addr().String(),
	}, &log)

	return log.String(), err
}

// expect runs a check for each of the states. The state before them is last.
func expect(t *testing.T, server *httptest.Server, folder, last string, states ...string) {
	t.Helper()

	for number, want := range states {
		var record map[string]any

		log, err := check(t.Context(), server, folder)
		//nolint:gosec // The test's own folder.
		data, readErr := os.ReadFile(filepath.Join(folder, "watchdog.json"))
		err = errors.Join(err, readErr, json.Unmarshal(data, &record))

		// Only a change gets into the log.
		logged := strings.Contains(log, `"event":"server-`+want+`"`)
		if err != nil || record["state"] != want || logged != (last != want) {
			t.Fatalf("check %d of %v: %v, %v\n%s", number, states, record, err, log)
		}

		last = want
	}
}

func TestHang(t *testing.T) {
	t.Parallel()

	folder, good := t.TempDir(), health(os.Getpid())
	server := serve(t, http.StatusOK, good)
	expect(t, server, folder, "", "answers", "answers")

	// So does the answer of a newer server, with a field that this one doesn't know.
	newer := serve(t, http.StatusOK, strings.Replace(good, "{", `{"mode":"safe",`, 1))
	expect(t, newer, folder, "answers", "answers")

	// Only a 200 that names a process counts as an answer.
	for _, wrong := range []*httptest.Server{
		serve(t, http.StatusInternalServerError, good),
		serve(t, http.StatusFound, good),
		serve(t, http.StatusOK, health(0)),
		serve(t, http.StatusOK, `{"up":true}`),
		serve(t, http.StatusOK, strings.Repeat(" ", 4<<10)+good),
	} {
		expect(t, wrong, folder, "answers", "silent")
		expect(t, server, folder, "silent", "answers")
	}

	server.Close()
	expect(t, server, folder, "answers", "silent", "silent")

	// A check that a signal cuts short isn't a miss.
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err := check(ctx, server, folder)
	if !errors.Is(err, context.Canceled) {
		t.Errorf("a check that was cut short: %v", err)
	}

	expect(t, server, folder, "silent", "hangs", "hangs")
}

// A process that's stopped or gone never counts as a server that hangs.
func TestDown(t *testing.T) {
	t.Parallel()

	process := exec.CommandContext(t.Context(), "sleep", "600")

	err := process.Start()
	if err != nil {
		t.Skip(err) // Windows doesn't have these programs.
	}

	t.Cleanup(func() { _ = errors.Join(process.Process.Kill(), process.Wait()) })

	folder, pid := t.TempDir(), process.Process.Pid
	server := serve(t, http.StatusOK, health(pid))
	expect(t, server, folder, "", "answers")
	server.Close()

	//nolint:gosec // This test's own child.
	err = exec.CommandContext(t.Context(), "kill", "-STOP", strconv.Itoa(pid)).Run()
	if err != nil {
		t.Fatal(err)
	}

	// The system may stop the process a moment after the signal.
	for range 100 {
		log, _ := check(t.Context(), server, folder)
		if strings.Contains(log, `"event":"server-paused"`) {
			break
		}
	}

	expect(t, server, folder, "paused", "paused", "paused", "paused")

	_ = errors.Join(process.Process.Kill(), process.Wait())

	expect(t, server, folder, "paused", "down", "down", "down", "down")

	// It answered, and was gone right after.
	expect(t, serve(t, http.StatusOK, health(pid)), folder, "down", "down")
}

func TestFailures(t *testing.T) {
	t.Parallel()

	folder := t.TempDir()

	for _, args := range [][]string{
		{"--unknown"},
		{service, "--address=127.0.0.1:1"},
		{service, "--address=localhost", "--folder=" + folder},
		{service, "--address=127.0.0.1:1", "--folder=" + folder + "/missing"},
	} {
		if watchdog.Run(t.Context(), args, io.Discard) == nil {
			t.Errorf("Run accepted %q", args)
		}
	}
}
