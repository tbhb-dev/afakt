// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package afaktwatchdognext_test exercises the linked afakt-watchdog-next binary.
package afaktwatchdognext_test

import (
	"cmp"
	"crypto/rand"
	"embed"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/rogpeppe/go-internal/testscript"

	"go.tbhb.dev/afakt/internal/platform/testutil"
)

// Bazel stamps the test and the binary with the same build label.
var version = "dev"

//go:embed testdata/*.txt
var scripts embed.FS

// answer names this process as the server's, until stopped is true. A test sets it while
// the server runs, so it can't swap the server's handler.
func answer(stopped *atomic.Bool) http.HandlerFunc {
	return func(writer http.ResponseWriter, request *http.Request) {
		if stopped.Load() {
			http.NotFound(writer, request)

			return
		}

		_, _ = fmt.Fprintf(writer, `{"status":"ok","pid":%d}`, os.Getpid())
	}
}

func TestScripts(t *testing.T) {
	t.Parallel()

	params, _ := testutil.CommandScripts(
		t, "afakt-watchdog-next", os.Getenv("AFAKT_WATCHDOG_NEXT_TEST_BINARY"), scripts,
	)
	params.Condition = func(name string) (bool, error) {
		return name == "unprivileged" && os.Getuid() > 0, nil
	}

	// Each script has a server.
	params.Setup = func(env *testscript.Env) error {
		stopped := new(atomic.Bool)
		server := httptest.NewServer(answer(stopped))
		env.Defer(server.Close)

		env.Values["stopped"] = stopped
		env.Setenv("ADDRESS", server.Listener.Addr().String())

		label := cmp.Or(version, "dev") + "\n"

		return os.WriteFile(filepath.Join(env.WorkDir, "label"), []byte(label), 0o600)
	}
	params.Cmds["stopserver"] = func(script *testscript.TestScript, neg bool, args []string) {
		stopped, ok := script.Value("stopped").(*atomic.Bool)
		if !ok || neg || len(args) != 0 {
			script.Fatalf("usage: stopserver")

			return // For the nil analyzer.
		}

		stopped.Store(true)
	}

	newServer(t, &params)
	testscript.Run(t, params)
}

// The check that finds a hang goes on to the restart even if the reader of its log has
// gone. No service manager has this service, so the restart fails, and the record says so.
func TestReaderHasGone(t *testing.T) {
	t.Parallel()

	stopped := new(atomic.Bool)

	server := httptest.NewServer(answer(stopped))
	defer server.Close()

	reader, log, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = log.Close() }()

	_ = reader.Close()

	folder := t.TempDir()
	binary := testutil.Binary(t, os.Getenv("AFAKT_WATCHDOG_NEXT_TEST_BINARY"))

	for _, status := range []int{0, 0, 0, 1} { // It answers once, and then misses three.
		//nolint:gosec // The program under test.
		check := exec.CommandContext(t.Context(), binary, "--service="+rand.Text(),
			"--address="+server.Listener.Addr().String(), "--folder="+folder)
		check.Stderr = log

		_ = check.Run() // The status says it all.
		if got := check.ProcessState.ExitCode(); got != status {
			t.Errorf("status %d, want %d", got, status)
		}

		stopped.Store(true)
	}

	record, err := os.ReadFile(filepath.Join(folder, "watchdog.json")) //nolint:gosec // Its own.
	if err != nil || !strings.HasPrefix(string(record), `{"state":"hangs",`) {
		t.Errorf("the record: %s, %v", record, err)
	}
}
