// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktwatchdog

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/bootstrap/watchdog"
	"go.tbhb.dev/afakt/internal/driver/service"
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

// hanging returns a server that has answered one check, and answers no more.
func hanging(t *testing.T, services *manager) watchdog.Options {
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

	options := watchdog.Options{
		Service: "server", Folder: t.TempDir(),
		Server: netip.MustParseAddrPort(server.Listener.Addr().String()),
	}

	err := check(t.Context(), options, io.Discard, services)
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
			err = errors.Join(err, check(t.Context(), options, log, services))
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
