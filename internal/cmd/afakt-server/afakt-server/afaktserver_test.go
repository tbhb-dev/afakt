// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktserver_test

import (
	"context"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	afaktserver "go.tbhb.dev/afakt/internal/cmd/afakt-server/afakt-server"
	"go.tbhb.dev/afakt/internal/cmdutil/service"
	"go.tbhb.dev/afakt/internal/support/testkit"
)

func TestMain(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		version, arg   string
		status         int
		stdout, stderr string
	}{
		{"v1.2.3", "--version", 0, "v1.2.3\n", ""},
		{"", "--version", 0, "dev\n", ""},
		{"", "--bad", 1, "", "error: usage: unknown flag: --bad\n"},
	} {
		var stdout, stderr strings.Builder

		streams := service.Streams{Stdout: &stdout, Stderr: &stderr, LookupEnv: os.LookupEnv}

		status := afaktserver.Main(t.Context(), test.version, []string{test.arg}, streams)
		if status != test.status || stdout.String() != test.stdout ||
			stderr.String() != test.stderr {
			t.Errorf("%s: status %d, stdout %q, stderr %q", test.arg, status, &stdout, &stderr)
		}
	}
}

func TestServer(t *testing.T) {
	for _, key := range []string{
		"CONFIG", "POSTGRES_URL", "NATS_URL", "TEMPORAL_ADDRESS", "TEMPORAL_NAMESPACE",
		"STORAGE_ASSETS",
	} {
		t.Setenv("AFAKT_"+key, "")
	}

	// On a Mac, the server keeps its database and socket under HOME. A socket's
	// path has a limit, and Bazel's own folder is too long for it.
	t.Setenv("TMPDIR", "/tmp")
	t.Setenv("HOME", t.TempDir())

	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()

	reader, writer := io.Pipe()
	done := make(chan int, 1)

	go func() {
		defer func() { _ = writer.Close() }()

		streams := service.Streams{Stdout: io.Discard, Stderr: writer, LookupEnv: os.LookupEnv}
		done <- afaktserver.Main(ctx, "", []string{"--port=0", "--no-user-config"}, streams)
	}()

	entry, _, err := testkit.AwaitTCP(reader)
	if err != nil || entry.Service != service.Server || entry.Source != "--port" {
		t.Fatalf("unexpected startup: %+v, %v", entry, err)
	}

	body, err := testkit.Get(ctx, entry.Address, "/api/v1/health")
	// On a Mac, the server has files of its own to check.
	if err != nil ||
		(body != `{"status":"ok"}` && body != `{"database":true,"model_socket":true,"socket":true}`) {
		t.Errorf("health: %q, %v", body, err)
	}

	cancel()

	if code := <-done; code != 0 {
		t.Errorf("exit %d", code)
	}
}
