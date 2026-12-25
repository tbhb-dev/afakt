// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktworker_test

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	afaktworker "go.tbhb.dev/afakt/internal/cmd/afakt-worker/afakt-worker"
	"go.tbhb.dev/afakt/internal/cmdutil/service"
	"go.tbhb.dev/afakt/internal/support/testkit"
)

func TestVersion(t *testing.T) {
	t.Parallel()

	// A build without a stamp has an empty version.
	for version, want := range map[string]string{"v1.2.3": "v1.2.3\n", "": "dev\n"} {
		var stdout, stderr strings.Builder

		streams := service.Streams{Stdout: &stdout, Stderr: &stderr, LookupEnv: os.LookupEnv}

		status := afaktworker.Main(t.Context(), version, []string{"--version"}, streams)
		if status != 0 || stdout.String() != want || stderr.String() != "" {
			t.Errorf("%q: status %d, stdout %q, stderr %q", version, status, &stdout, &stderr)
		}
	}
}

func TestWorker(t *testing.T) {
	t.Setenv("AFAKT_CONFIG", "")

	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()

	reader, writer := io.Pipe()
	done := make(chan int, 1)

	go func() {
		defer func() { _ = writer.Close() }()

		streams := service.Streams{Stdout: io.Discard, Stderr: writer, LookupEnv: os.LookupEnv}
		done <- afaktworker.Main(ctx, "", []string{"--port=0", "--no-user-config"}, streams)
	}()

	entry, _, err := testkit.AwaitTCP(reader)
	if err != nil || entry.Service != service.Worker || entry.Source != "--port" {
		t.Fatalf("unexpected startup: %+v, %v", entry, err)
	}

	body, err := testkit.Get(ctx, entry.Address, "/healthz")
	if err != nil || body != fmt.Sprintf(`{"status":"ok","pid":%d}`, os.Getpid()) {
		t.Errorf("health: %q, %v", body, err)
	}

	cancel()

	if code := <-done; code != 0 {
		t.Errorf("exit %d", code)
	}
}
