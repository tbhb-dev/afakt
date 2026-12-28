// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package worker_test

import (
	"bufio"
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/bootstrap/worker"
	"go.tbhb.dev/afakt/internal/config"
	"go.tbhb.dev/afakt/internal/driver/files"
	"go.tbhb.dev/afakt/internal/driver/files/host"
)

// start runs a worker. It returns the lines of its log, and how it ended.
func start(
	ctx context.Context, cfg config.Config, lookup func(string) (string, bool),
) (<-chan string, <-chan error) {
	lines, ended := make(chan string, 64), make(chan error, 1)
	reader, writer := io.Pipe()

	go func() {
		defer close(lines)

		for scanner := bufio.NewScanner(reader); scanner.Scan(); {
			lines <- scanner.Text()
		}
	}()

	go func() {
		err := worker.Run(lookup)(ctx, slog.New(slog.NewTextHandler(writer, nil)), cfg)
		ended <- errors.Join(err, writer.Close())
	}()

	return lines, ended
}

// A worker without a name only answers health checks. It reads no settings for workloads,
// and a nil lookup would show that it does.
func TestRunUnnamed(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	var cfg config.Config

	cfg.Source = "test"
	lines, ended := start(ctx, cfg, nil)

	line := <-lines
	_, address, found := strings.Cut(line, " service=worker source=test address=127.0.0.1:")

	port, err := strconv.ParseUint(address, 10, 16)
	if !found || err != nil {
		t.Fatalf("logged %q: %v", line, err)
	}

	request, err := http.NewRequestWithContext(
		ctx, http.MethodGet, "http://127.0.0.1:"+address+"/healthz", nil,
	)
	if err != nil {
		t.Fatal(err)
	}

	answer, err := http.DefaultClient.Do(request)
	if err != nil || answer == nil {
		t.Fatal(err)

		return // for nilaway, which doesn't see that Fatal ends the test
	}

	_ = answer.Body.Close()

	// A second worker can't have the port of the first.
	cfg.Port = uint16(port)
	_, refused := start(ctx, cfg, nil)

	err = <-refused
	if answer.StatusCode != http.StatusOK || err == nil ||
		!strings.HasPrefix(err.Error(), "worker: listen on port "+address) {
		t.Fatalf("health %d, on a port in use: %v", answer.StatusCode, err)
	}

	cancel()

	err = <-ended
	if err != nil {
		t.Fatal(err)
	}
}

// standIn takes one connection in Temporal's place and never answers. The channel closes
// once a worker has dialed.
func standIn(ctx context.Context, t *testing.T) (string, <-chan struct{}) {
	t.Helper()

	var listen net.ListenConfig

	listener, err := listen.Listen(ctx, "tcp4", "127.0.0.1:0")
	if err != nil || listener == nil {
		t.Fatal(err)

		return "", nil // for nilaway, which doesn't see that Fatal ends the test
	}

	t.Cleanup(func() { _ = listener.Close() })

	dialed := make(chan struct{})

	go func() {
		conn, failed := listener.Accept()
		if failed != nil || conn == nil {
			return
		}

		close(dialed)
		<-ctx.Done()

		_ = conn.Close()
	}()

	return listener.Addr().String(), dialed
}

// holdSlot takes the place of a supervisor that still runs the workload named held.
func holdSlot(t *testing.T, path string) func() error {
	t.Helper()

	err := errors.Join(
		os.Mkdir(filepath.Dir(path), 0o700),
		os.WriteFile(path, []byte("held"), 0o600),
	)
	if err != nil {
		t.Fatal(err)
	}

	lock, err := host.New().TryLock(path, files.Exclusive)
	if err != nil || lock == nil {
		t.Fatal(err)

		return nil // for nilaway, which doesn't see that Fatal ends the test
	}

	return lock.Unlock
}

// Safety: a named worker reaches Temporal only once no supervisor holds its slot.
func TestRunNamed(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	var cfg config.Config

	address, dialed := standIn(ctx, t)
	cfg.Source, cfg.WorkerName = "test", "alpha"
	cfg.TemporalAddress, cfg.TemporalNamespace = address, "ns"

	assets := t.TempDir()
	release := holdSlot(t, filepath.Join(assets, "local", ".worker-alpha"))
	settings := map[string]string{
		"HOME": assets, "XDG_RUNTIME_DIR": "/tmp", "AFAKT_STORAGE_ASSETS": assets,
	}
	lines, ended := start(ctx, cfg, func(name string) (string, bool) {
		value, ok := settings[name]

		return value, ok
	})

	line := <-lines
	if !strings.HasSuffix(line, ` msg="worker slot check" workload=held`) {
		t.Fatalf("logged %q", line)
	}

	select {
	case <-dialed:
		t.Fatal("the worker dialed Temporal while its slot was held")
	default:
	}

	err := release()
	if err != nil {
		t.Fatal(err)
	}

	select {
	case <-dialed:
	case err = <-ended:
		t.Fatalf("ended without dialing Temporal: %v", err)
	}

	cancel()

	err = <-ended
	if err == nil || !strings.HasPrefix(err.Error(), "worker: dial Temporal: ") {
		t.Fatal(err)
	}
}
