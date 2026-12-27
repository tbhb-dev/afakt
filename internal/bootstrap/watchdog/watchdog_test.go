// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package watchdog_test

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/bootstrap/watchdog"
	"go.tbhb.dev/afakt/internal/driver/service"
)

const serverName = "server"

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

	log := slog.New(slog.NewTextHandler(&text, nil))
	options := watchdog.Options{
		Service: serverName, Folder: t.TempDir(),
		Server: netip.MustParseAddrPort(server.Listener.Addr().String()),
	}
	err := watchdog.WithService(t.Context(), options, log, &services)

	hangs.Store(true)

	// The older one has the later name.
	path, old := filepath.Join(options.Folder, dump), time.Now().Add(-time.Hour)
	older := filepath.Join(options.Folder, "server-dump-20261225T050000Z.txt")
	err = errors.Join(err, os.WriteFile(path, []byte("stacks"), 0o600),
		os.WriteFile(older, []byte("stacks"), 0o600), os.Chtimes(older, old, old))

	for range 3 {
		err = errors.Join(err, watchdog.WithService(t.Context(), options, log, &services))
	}

	record, readErr := os.ReadFile(filepath.Join(options.Folder, "watchdog.json"))
	if errors.Join(err, readErr) != nil || services.dumps != 1 || services.restarts != 1 ||
		!strings.HasPrefix(string(record), `{"state":"restarted",`) ||
		!strings.Contains(text.String(), "afakt.server.dump="+dump) {
		t.Errorf("%v, %v, now %+v, the record %s\n%s", err, readErr, services, record, &text)
	}

	options.Folder = filepath.Join(options.Folder, "missing")

	err = watchdog.WithService(t.Context(), options, slog.New(slog.DiscardHandler), &services)
	if !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a check without its folder: %v", err)
	}
}
