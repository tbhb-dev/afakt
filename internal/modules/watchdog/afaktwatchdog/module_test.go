// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktwatchdog_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"go.tbhb.dev/afakt/internal/modules/watchdog/afaktwatchdog"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/service"
)

// Options that a check accepts.
const (
	serviceFlag = "--service=afakt"
	addressFlag = "--address=127.0.0.1:1"
	hereFlag    = "--folder=here"
)

const (
	serverName = "server"
	devVersion = "dev"
)

// manager is a service manager whose only service is this process.
type manager struct {
	service.Unsupported

	restarts, dumps int
}

func (*manager) Process(_ context.Context, name string) (int, error) {
	if name != serverName {
		return 0, nil
	}

	return os.Getpid(), nil
}

func (m *manager) Restart(_ context.Context, name string) error {
	if name == serverName {
		m.restarts++
	}

	return nil
}

func (m *manager) RequestDump(_ context.Context, name string, pid int) error {
	if name == serverName && pid == os.Getpid() {
		m.dumps++
	}

	return nil
}

// writeDump leaves a stack dump that's this much later than now.
func writeDump(folder, name string, later time.Duration) error {
	path, written := filepath.Join(folder, name), time.Now().Add(later)

	return errors.Join(os.WriteFile(path, []byte("stacks"), 0o600),
		os.Chtimes(path, written, written))
}

func readRecord(folder string) ([]byte, error) {
	root, err := os.OpenRoot(folder)
	if err != nil {
		return nil, errors.Join(err)
	}

	defer func() { _ = root.Close() }()

	data, err := root.ReadFile("watchdog.json")

	return data, errors.Join(err)
}

func runMain(ctx context.Context, t *testing.T, deps afaktwatchdog.Deps) int {
	t.Helper()

	module, err := afaktwatchdog.New(deps)
	if err != nil {
		t.Fatal(err)

		return 0 // For the nil analyzer.
	}

	return module.Exit(module.Run(ctx))
}

func checkMissingFolder(t *testing.T, services *manager, address, folder string) {
	t.Helper()

	missingArgs := []string{
		"--service=" + serverName,
		"--address=" + address,
		"--folder=" + filepath.Join(folder, "missing"),
	}

	module, err := afaktwatchdog.New(afaktwatchdog.Deps{
		Service: services,
		Stdout:  io.Discard,
		Stderr:  io.Discard,
		Version: devVersion,
		Args:    missingArgs,
	})
	if err != nil {
		t.Fatal(err)
	}

	err = module.Run(t.Context())
	if !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a check without its folder: %v", err)
	}
}

// Each part gets what it needs: the service its name, the probe the server's address, and
// the record and the dumps their folder.
func TestCheck(t *testing.T) {
	t.Parallel()

	const dump = "server-dump-20261224T050000Z.txt"

	var (
		hangs    atomic.Bool
		services manager
		text     strings.Builder
	)

	server := httptest.NewServer(http.HandlerFunc(
		func(writer http.ResponseWriter, _ *http.Request) {
			if hangs.Load() {
				writer.WriteHeader(http.StatusInternalServerError)
			}

			_, _ = fmt.Fprintf(writer, `{"pid":%d}`, os.Getpid())
		},
	))
	defer server.Close()

	folder := t.TempDir()
	args := []string{
		"--service=" + serverName,
		"--address=" + server.Listener.Addr().String(),
		"--folder=" + folder,
	}

	deps := afaktwatchdog.Deps{
		Service: &services, Stdout: io.Discard, Stderr: &text, Version: devVersion, Args: args,
	}
	if status := runMain(t.Context(), t, deps); status != 0 {
		t.Errorf("first check status %d\n%s", status, &text)
	}

	hangs.Store(true)

	// The older one has the later name. A file system can date a new file a moment too early.
	err := errors.Join(writeDump(folder, dump, time.Minute),
		writeDump(folder, "server-dump-20261225T050000Z.txt", -time.Hour))

	for range 3 {
		if status := runMain(t.Context(), t, deps); status != 0 {
			t.Errorf("check status %d\n%s", status, &text)
		}
	}

	record, readErr := readRecord(folder)
	if errors.Join(err, readErr) != nil || services.dumps != 1 || services.restarts != 1 ||
		!strings.HasPrefix(string(record), `{"state":"restarted",`) ||
		!strings.Contains(text.String(), `"afakt.server.dump":"`+dump+`"`) {
		t.Errorf("%v, %v, now %+v, the record %s\n%s", err, readErr, services, record, &text)
	}

	checkMissingFolder(t, &services, server.Listener.Addr().String(), folder)
}

func TestMain(t *testing.T) {
	t.Parallel()

	const usage = "error: usage: it needs --service, --address and --folder\n"

	for _, test := range []struct {
		args           []string
		status         int
		stdout, stderr string
	}{
		{[]string{"--version"}, 0, "v1.2.3\n", ""},
		{[]string{serviceFlag, addressFlag}, 1, "", usage},
		{[]string{addressFlag, hereFlag}, 1, "", usage},
		{[]string{serviceFlag, hereFlag}, 1, "", usage},
		{
			[]string{serviceFlag, addressFlag, hereFlag, "more"},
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
			"error: usage: invalid value for --address, which takes the server's IP address and port\n",
		},
	} {
		var stdout, stderr strings.Builder

		status := runMain(t.Context(), t, afaktwatchdog.Deps{
			Service: nil, Stdout: &stdout, Stderr: &stderr, Version: "v1.2.3", Args: test.args,
		})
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

		status := runMain(t.Context(), t, afaktwatchdog.Deps{
			Service: nil, Stdout: stdout, Stderr: &stderr,
			Version: devVersion, Args: []string{"--version"},
		})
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

		status := runMain(ctx, t, afaktwatchdog.Deps{
			Service: nil, Stdout: io.Discard, Stderr: stderr, Version: devVersion,
			Args: []string{serviceFlag, addressFlag, "--folder=" + folder},
		})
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

		status := runMain(t.Context(), t, afaktwatchdog.Deps{
			Service: nil, Stdout: io.Discard, Stderr: stderr,
			Version: devVersion, Args: []string{},
		})
		if took := time.Since(start); status != 1 || took != time.Second {
			t.Errorf("status %d after %v", status, took)
		}

		_ = reader.Close()
	})
}
