// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktwatchdog_test

import (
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

// Options that a check accepts.
const service, address, here = "--service=afakt", "--address=127.0.0.1:1", "--folder=here"

func TestMain(t *testing.T) {
	t.Parallel()

	const usage = "error: usage: it needs --service, --address and --folder\n"

	for _, test := range []struct {
		args           []string
		status         int
		stdout, stderr string
	}{
		{[]string{"--version"}, 0, "v1.2.3\n", ""},
		{[]string{service, address}, 1, "", usage},
		{[]string{address, here}, 1, "", usage},
		{[]string{service, here}, 1, "", usage},
		{
			[]string{service, address, here, "more"},
			1, "",
			"error: usage: unknown command \"more\" for \"afakt-watchdog\"\n",
		},
		{
			[]string{"--unknown"},
			1, "",
			"error: usage: unknown flag: --unknown\n",
		},
		{
			[]string{"--address=localhost"},
			1, "",
			"error: usage: invalid argument \"localhost\" for \"--address\" flag: not an ip:port\n",
		},
	} {
		var stdout, stderr strings.Builder

		status := afaktwatchdog.Main(t.Context(), "v1.2.3", test.args, &stdout, &stderr)
		if status != test.status || stdout.String() != test.stdout ||
			stderr.String() != test.stderr {
			t.Errorf("%q: status %d, stdout %q, stderr %q", test.args, status, &stdout, &stderr)
		}
	}
}

// Nothing takes the version, which stands for a check that hangs.
func TestTimeLimit(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		var stderr strings.Builder

		start := time.Now()
		reader, stdout := io.Pipe()

		status := afaktwatchdog.Main(t.Context(), "dev", []string{"--version"}, stdout, &stderr)
		if took := time.Since(start); status != 1 || took != time.Minute ||
			stderr.String() != "error: failure: the check didn't end within 1m0s\n" {
			t.Errorf("status %d after %v: %q", status, took, &stderr)
		}

		_ = reader.Close()
	})
}

// stuck takes nothing until it's closed. An io.Pipe would let the error wait for the log in
// a way that stops the test's clock.
type stuck chan struct{}

func (s stuck) Write([]byte) (int, error) {
	<-s

	return 0, os.ErrClosed
}

// The log and the error each wait a second for a reader. The record is damaged, so the
// check has something to log. A signal ended it, so it asks no server.
func TestLogAndErrorWithoutReader(t *testing.T) {
	t.Parallel()

	folder := t.TempDir()

	err := os.WriteFile(filepath.Join(folder, "watchdog.json"), []byte("{"), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		cancel()

		start, stderr := time.Now(), make(stuck)

		status := afaktwatchdog.Main(ctx, "dev", []string{
			service, address, "--folder=" + folder,
		}, io.Discard, stderr)
		if took := time.Since(start); status != 2 || took != 2*time.Second {
			t.Errorf("status %d after %v", status, took)
		}

		close(stderr)
	})
}

func TestNobodyReadsTheError(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		start := time.Now()
		reader, stderr := io.Pipe()

		status := afaktwatchdog.Main(t.Context(), "dev", []string{}, io.Discard, stderr)
		if took := time.Since(start); status != 1 || took != time.Second {
			t.Errorf("status %d after %v", status, took)
		}

		_ = reader.Close()
	})
}
