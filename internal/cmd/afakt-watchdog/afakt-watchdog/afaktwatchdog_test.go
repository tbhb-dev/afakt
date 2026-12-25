// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktwatchdog_test

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	afaktwatchdog "go.tbhb.dev/afakt/internal/cmd/afakt-watchdog/afakt-watchdog"
)

func TestMain(t *testing.T) {
	t.Parallel()

	const usage = "error: it needs --service, --address and --folder, and nothing else\n"

	for _, test := range []struct {
		args           []string
		status         int
		stdout, stderr string
	}{
		{[]string{"--version"}, 0, "v1.2.3\n", ""},
		{[]string{"--service=afakt"}, 1, "", usage},
	} {
		var stdout, stderr strings.Builder

		status := afaktwatchdog.Main(t.Context(), "v1.2.3", test.args, &stdout, &stderr)
		if status != test.status || stdout.String() != test.stdout ||
			stderr.String() != test.stderr {
			t.Errorf("%q: status %d, stdout %q, stderr %q", test.args, status, &stdout, &stderr)
		}
	}
}

// stuckLog takes no entry of the log until it's closed, like a disk that hangs. It
// does take the line that says why the program ends.
type stuckLog struct {
	closed chan struct{}
	last   string
}

func (l *stuckLog) Write(data []byte) (int, error) {
	if bytes.HasPrefix(data, []byte("{")) {
		<-l.closed

		return 0, os.ErrClosed
	}

	l.last = string(data)

	return len(data), nil
}

// The check hangs at its first entry, about a damaged record, before it asks a server.
func TestTimeLimit(t *testing.T) {
	t.Parallel()

	folder := t.TempDir()
	record := filepath.Join(folder, "watchdog.json")

	err := os.WriteFile(record, []byte("{"), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	synctest.Test(t, func(t *testing.T) {
		start, stderr := time.Now(), &stuckLog{closed: make(chan struct{}), last: ""}

		// The check ends as soon as its log does, so that it asks no server.
		ctx, cancel := context.WithCancel(t.Context())
		status := afaktwatchdog.Main(ctx, "dev", []string{
			"--service=afakt", "--address=127.0.0.1:1", "--folder=" + folder,
		}, stderr, stderr)
		took := time.Since(start)

		cancel()
		close(stderr.closed)

		if status != 1 || took != time.Minute ||
			stderr.last != "error: the check didn't end within 1m0s\n" {
			t.Errorf("status %d after %v: %q", status, took, stderr.last)
		}
	})
}

func TestNobodyReadsTheError(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		start := time.Now()
		reader, stderr := io.Pipe()

		status := afaktwatchdog.Main(t.Context(), "dev", nil, io.Discard, stderr)
		if took := time.Since(start); status != 1 || took != time.Second {
			t.Errorf("status %d after %v", status, took)
		}

		_ = reader.Close()
	})
}
