// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afakt_test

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

	"go.tbhb.dev/afakt/internal/support/testkit"
)

const otherAnswer = "the other program"

func TestPortTaken(t *testing.T) {
	t.Parallel()

	release := t.TempDir()
	program := install(t, release, testkit.Binary(t, os.Getenv("AFAKT_TEST_BINARY")), "afakt")
	install(t, release, testkit.Binary(t, os.Getenv("AFAKT_SERVER_TEST_BINARY")), "afakt-server")

	other, port := otherProgram(t)
	address := other.Listener.Addr().String()
	folder := shortFolder(t)

	// Windows can take over ten seconds to start a new program.
	const limit = time.Minute

	ctx, cancel := context.WithTimeout(t.Context(), limit)
	defer cancel()

	cmd := serverCommand(ctx, program, folder, port, "server", "start")

	output, err := cmd.CombinedOutput()
	if ctx.Err() != nil || cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != 1 {
		t.Fatalf("want exit 1 within %s, got %v: %s", limit, err, output)
	}

	text := string(output)
	// One line has both the address and the advice.
	advice := regexp.MustCompile("listen on " + regexp.QuoteMeta(address) + ": .*--port")
	if !advice.MatchString(text) || strings.Contains(text, "server-already-running") {
		t.Errorf("want only an error with %s and --port: %s", address, text)
	}

	got, err := testkit.Get(t.Context(), address, "/")
	if err != nil || got != otherAnswer {
		t.Errorf("the other program answers %q, %v", got, err)
	}

	other.Close()

	// The end of this time also ends a server that hangs, and with it the wait for it.
	ctx, cancel = context.WithTimeout(t.Context(), time.Minute)

	cmd = serverCommand(ctx, program, folder, port, "server", "start")
	server := runServer(t, cmd, filepath.Join(folder, "run"))

	t.Cleanup(func() {
		cancel()

		_ = cmd.Wait() // It reports the kill.
	})

	err = <-server.ready
	if err != nil {
		t.Fatalf("the start on the free port: %v", err)
	}

	_, err = testkit.Get(ctx, address, "/healthz")
	if err != nil {
		t.Error(err)
	}
}

// otherProgram answers on a port of 127.0.0.1 until the test closes it.
func otherProgram(t *testing.T) (*httptest.Server, string) {
	t.Helper()

	other := httptest.NewUnstartedServer(
		http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = io.WriteString(w, otherAnswer)
		}),
	)
	_ = other.Listener.Close()

	var port string

	other.Listener, port = takePort(t)
	other.Start()
	t.Cleanup(other.Close)

	return other, port
}

// takePort listens on a free port of 127.0.0.1 below those that systems give to
// programs that ask for any port. So nothing else gets it by chance once it's free
// again.
func takePort(t *testing.T) (net.Listener, string) {
	t.Helper()

	const first, count = 20000, 10000

	var config net.ListenConfig

	for tries := 100; ; tries-- {
		port := strconv.Itoa(first + rand.N(count)) //nolint:gosec // It isn't a secret.

		listener, err := config.Listen(t.Context(), "tcp", net.JoinHostPort("127.0.0.1", port))
		if err == nil {
			return listener, port
		}

		if tries == 0 {
			t.Fatal(err)
		}
	}
}
