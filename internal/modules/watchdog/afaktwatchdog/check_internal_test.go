// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktwatchdog

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	watchdogcli "go.tbhb.dev/afakt/internal/modules/watchdog/internal/cli/afaktwatchdog"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/service"
)

// manager is a service manager whose only service is this process.
type manager struct {
	service.Unsupported

	restarts, dumps int
}

func (*manager) Process(context.Context, string) (int, error) { return os.Getpid(), nil }

func (m *manager) Restart(context.Context, string) error {
	m.restarts++

	return nil
}

func (m *manager) RequestDump(context.Context, string, int) error {
	m.dumps++

	return nil
}

// run does one check with this service manager.
func (m *manager) run(ctx context.Context, options watchdogcli.Options, log *slog.Logger) error {
	mod, err := New(Deps{
		Service: m, Stdout: io.Discard, Stderr: io.Discard, Version: "dev", Args: nil,
	})
	if err != nil {
		return err
	}

	return mod.withService(ctx, options, log)
}

// hanging returns a server that has answered one check, and answers no more.
func hanging(t *testing.T, services *manager) watchdogcli.Options {
	t.Helper()

	var hangs atomic.Bool

	server := httptest.NewServer(http.HandlerFunc(
		func(writer http.ResponseWriter, _ *http.Request) {
			if hangs.Load() {
				writer.WriteHeader(http.StatusInternalServerError)
			}

			_, _ = io.WriteString(writer, `{"pid":`+strconv.Itoa(os.Getpid())+`}`)
		},
	))
	t.Cleanup(server.Close)

	options := watchdogcli.Options{
		Service: "server", Folder: t.TempDir(),
		Server: netip.MustParseAddrPort(server.Listener.Addr().String()),
	}

	err := check(t.Context(), options, io.Discard, services.run)
	if err != nil {
		t.Fatal(err)
	}

	hangs.Store(true)

	return options
}

// A full pipe that nobody reads holds up neither the request for a dump nor the restart.
func TestNobodyReadsTheLog(t *testing.T) {
	t.Parallel()

	services := new(manager)
	options := hanging(t, services)

	reader, log, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = errors.Join(reader.Close(), log.Close()) })

	// No system's pipe holds this much, so this goes on until the test closes the reader.
	go func() { _, _ = log.Write(make([]byte, 1<<20)) }()

	_, err = reader.Read(make([]byte, 1)) // Once it has begun, nothing else gets in.
	if err != nil {
		t.Fatal(err)
	}

	ended := make(chan error, 1)

	go func() {
		var err error
		for range 3 {
			err = errors.Join(err, check(t.Context(), options, log, services.run))
		}

		ended <- err
	}()

	select {
	case err := <-ended:
		if err != nil || services.dumps != 1 || services.restarts != 1 {
			t.Errorf("%v, now %+v", err, services)
		}
	case <-time.After(limit):
		t.Error("the check waits for its log")

		_ = reader.Close()

		<-ended //nolint:errcheck // Too late, whatever it says.
	}
}

// held is a reader of the log that takes nothing until it's closed.
type held struct {
	text  strings.Builder
	taken chan struct{}
}

func (h *held) Write(line []byte) (int, error) {
	<-h.taken

	_, _ = h.text.Write(line)

	return len(line), nil
}

// Behind the line that the reader holds up, the log keeps 16 more, and drops the rest.
func TestLogKeepsSixteenLines(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		var (
			options watchdogcli.Options
			stderr  held
		)

		stderr.taken = make(chan struct{})
		run := func(ctx context.Context, _ watchdogcli.Options, log *slog.Logger) error {
			log.WarnContext(ctx, "held", "event", "first")
			synctest.Wait()

			for range 20 {
				log.InfoContext(ctx, "kept or dropped")
			}

			close(stderr.taken)

			return io.ErrUnexpectedEOF
		}

		err := check(t.Context(), options, &stderr, run)
		lines := strings.Split(strings.TrimSpace(stderr.text.String()), "\n")

		if !errors.Is(err, io.ErrUnexpectedEOF) || len(lines) != 1+16 ||
			!strings.HasSuffix(lines[0],
				`"level":"WARN","msg":"held","service":"watchdog","event":"first"}`) {
			t.Errorf("%v, %d lines, the first is %s", err, len(lines), lines[0])
		}
	})
}
