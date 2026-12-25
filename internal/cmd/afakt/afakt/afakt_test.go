// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afakt_test

import (
	"context"
	"io"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/cmd/afakt/afakt"
	"go.tbhb.dev/afakt/internal/support/testkit"
)

func TestVersion(t *testing.T) {
	t.Setenv("AFAKT_SERVER_PORT", "invalid")
	t.Setenv("AFAKT_CONFIG", t.TempDir())

	for _, arg := range []string{"--version", "version"} {
		var stdout, stderr strings.Builder

		build := afakt.BuildInfo{Version: "v1.2.3"}

		code := afakt.Main(t.Context(), build, []string{arg}, &stdout, &stderr)
		if code != 0 || stdout.String() != "v1.2.3\n" || stderr.Len() != 0 {
			t.Errorf("%s: exit %d, stdout %q, stderr %q", arg, code, &stdout, &stderr)
		}
	}
}

func startWorker(ctx context.Context, t *testing.T) {
	t.Helper()

	ctx, cancel := context.WithCancel(ctx)
	reader, writer := io.Pipe()
	done := make(chan int, 1)

	go func() {
		defer func() { _ = writer.Close() }()

		args := []string{"worker", "start", "--port=0", "--no-user-config"}
		done <- afakt.Main(ctx, afakt.BuildInfo{Version: "dev"}, args, io.Discard, writer)
	}()

	t.Cleanup(func() {
		cancel()

		_ = reader.Close()

		if code := <-done; code != 0 {
			t.Errorf("exit %d", code)
		}
	})

	entry, _, err := testkit.AwaitTCP(reader)
	if err != nil {
		t.Fatal(err)
	}

	if entry.Service != "worker" || entry.Source != "--port" {
		t.Fatalf("unexpected startup: %+v", entry)
	}

	_, err = testkit.Get(ctx, entry.Address, "/healthz")
	if err != nil {
		t.Error(err)
	}
}

func TestWorker(t *testing.T) {
	for _, key := range []string{
		"CONFIG", "POSTGRES_URL", "NATS_URL", "TEMPORAL_ADDRESS", "TEMPORAL_NAMESPACE",
	} {
		t.Setenv("AFAKT_"+key, "")
	}

	t.Setenv("AFAKT_NO_USER_CONFIG", "true")

	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	t.Cleanup(cancel)

	startWorker(ctx, t)
}

// No program is beside this test. With one, the test would become the server.
func TestMissingServer(t *testing.T) {
	t.Parallel()

	var stdout, stderr strings.Builder

	build := afakt.BuildInfo{Version: "dev"}

	code := afakt.Main(t.Context(), build, []string{"server", "start"}, &stdout, &stderr)
	if code != 1 || stdout.Len() != 0 ||
		!strings.HasPrefix(stderr.String(), "error: failure: afakt-server is missing from ") {
		t.Errorf("exit %d, stdout %q, stderr %q", code, &stdout, &stderr)
	}
}
