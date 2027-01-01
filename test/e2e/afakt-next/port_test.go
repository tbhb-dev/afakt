// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktnext_test

import (
	"context"
	"io"
	"math/rand/v2"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads/workloadstest"
	"go.tbhb.dev/afakt/internal/platform/testutil"
)

const otherAnswer = "the other program"

func TestPortTaken(t *testing.T) {
	t.Parallel()

	binary := testutil.Binary(t, os.Getenv("AFAKT_SERVER_NEXT_TEST_BINARY"))
	other := otherProgram(t)
	address := other.Listener.Addr().String()
	folder := workloadstest.Folder(t)

	const limit = time.Minute

	ctx, cancel := context.WithTimeout(t.Context(), limit)
	defer cancel()

	cmd := serverCommand(ctx, binary, folder, address)

	output, err := cmd.CombinedOutput()
	if ctx.Err() != nil || cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != 1 {
		t.Fatalf("want exit 1 within %s, got %v: %s", limit, err, output)
	}

	text := string(output)
	// One line has both the address and the advice.
	advice := regexp.MustCompile("listen on " + regexp.QuoteMeta(address) + ": .*--health-address")
	if !advice.MatchString(text) || strings.Contains(text, "server-already-running") {
		t.Errorf("want only an error with %s and --health-address: %s", address, text)
	}

	got, err := testutil.Get(t.Context(), address, "/")
	if err != nil || got != otherAnswer {
		t.Errorf("the other program answers %q, %v", got, err)
	}

	other.Close()

	// The end of this time also ends a server that hangs, and with it the wait for it.
	restart, stop := context.WithTimeout(t.Context(), limit)
	defer stop()

	cmd = serverCommand(restart, binary, folder, address)
	server := runServer(t, cmd, folder)

	err = <-server.ready
	if err != nil {
		t.Fatalf("the start on the free port: %v", err)
	}

	t.Run("same data folder", func(t *testing.T) {
		checkSharedDataFolder(t, binary, folder)
	})

	_, err = testutil.Get(restart, address, "/healthz")
	if err != nil {
		t.Error(err)
	}
}

func checkSharedDataFolder(t *testing.T, binary, folder string) {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()

	cmd := serverCommand(ctx, binary, folder, anyAddress)
	output, err := cmd.CombinedOutput()

	if ctx.Err() != nil || cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != 1 {
		t.Fatalf("second server: want exit 1, got %v: %s", err, output)
	}

	// The lock resolves symlinks, including /tmp on macOS.
	resolved, err := filepath.EvalSymlinks(folder)
	if err != nil {
		t.Fatal(err)
	}

	want := "server-already-running: another afakt server uses the folder " + resolved
	if !strings.Contains(string(output), want) {
		t.Errorf("second server: want %q in %s", want, output)
	}
}

// otherProgram answers on a port of 127.0.0.1 until the test closes it.
func otherProgram(t *testing.T) *httptest.Server {
	t.Helper()

	other := httptest.NewUnstartedServer(
		http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = io.WriteString(w, otherAnswer)
		}),
	)
	_ = other.Listener.Close()

	other.Listener = takePort(t)
	other.Start()
	t.Cleanup(other.Close)

	return other
}

// takePort listens on a free port of 127.0.0.1 below those that systems give to
// programs that ask for any port. So nothing else gets it by chance once it's free
// again.
func takePort(t *testing.T) net.Listener {
	t.Helper()

	const first, count = 20000, 10000

	var config net.ListenConfig

	for tries := 100; ; tries-- {
		port := strconv.Itoa(first + rand.N(count)) //nolint:gosec // It isn't a secret.

		listener, err := config.Listen(t.Context(), "tcp", net.JoinHostPort("127.0.0.1", port))
		if err == nil {
			return listener
		}

		if tries == 0 {
			t.Fatal(err)
		}
	}
}
