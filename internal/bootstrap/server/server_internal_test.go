// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package server

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/outbound/temporalserver"
	"go.tbhb.dev/afakt/internal/config"
)

const unixNetwork = "unix"

// Capture the actual ephemeral ports without reserving and releasing a port.
type listenerLog struct {
	slog.Handler

	addresses chan string
}

func (l listenerLog) Handle(ctx context.Context, record slog.Record) error {
	// First, because a test that has the addresses can read the log.
	err := l.Handler.Handle(ctx, record)

	if record.Message == "listening" {
		record.Attrs(func(attr slog.Attr) bool {
			if attr.Key == "address" {
				l.addresses <- attr.Value.String()
			}

			return true
		})
	}

	return err //nolint:wrapcheck // slog ignores it, and no test looks at it.
}

func (l listenerLog) WithAttrs(attrs []slog.Attr) slog.Handler {
	return listenerLog{l.Handler.WithAttrs(attrs), l.addresses}
}

func requireOK(t *testing.T, err error) {
	t.Helper()

	if err != nil {
		t.Fatal(err)
	}
}

// socketFolder returns a private folder whose path is short enough for a socket.
func socketFolder(t *testing.T) string {
	t.Helper()

	//nolint:usetesting // Bazel's own folder is too long for a socket.
	folder, err := os.MkdirTemp("/tmp", "afakt")
	requireOK(t, err)
	t.Cleanup(func() { requireOK(t, os.RemoveAll(folder)) })

	return folder
}

// askForDump asks this process for a stack dump, on a system that has the signal. If the
// server doesn't catch it, the test's process ends.
func askForDump(t *testing.T) {
	t.Helper()

	self, err := os.FindProcess(os.Getpid())
	requireOK(t, err)

	if self.Signal(syscall.Signal(0)) == nil {
		requireOK(t, self.Signal(syscall.SIGQUIT))
	}
}

const temporalAddress, temporalNamespace = "AFAKT_TEMPORAL_ADDRESS", "AFAKT_TEMPORAL_NAMESPACE"

// TestMain starts one Temporal for all servers. SQLite keeps the database of a stopped one
// in memory, and one for each took over a gigabyte.
func TestMain(m *testing.M) {
	temporal, err := temporalserver.Start(
		context.Background(), "test", "", slog.New(slog.DiscardHandler),
	)
	if err != nil || temporal == nil {
		panic(err)
	}

	err = errors.Join(os.Setenv(temporalAddress, temporal.GetFrontendHostPort()),
		os.Setenv(temporalNamespace, temporal.GetDefaultNamespace()))
	if err != nil {
		panic(err)
	}

	os.Exit(m.Run())
}

func listenerConfig(host, socket string) config.Config {
	var unset config.Config

	addresses := unset.Addresses
	addresses.TemporalAddress = os.Getenv(temporalAddress)
	addresses.TemporalNamespace = os.Getenv(temporalNamespace)

	return config.Config{
		Addresses:            addresses,
		Folders:              unset.Folders,
		PostgresPasswordFile: "", NATSCredsFile: "", WebhookSecretFile: "",
		Version: "test",

		Port: 0, Source: "test", WorkerName: "",
		Server: config.Server{
			API: host, Socket: socket,
			UnauthenticatedBinds: []string{"loopback", "unix", "100.64.0.0/10"},
			WebOrigin:            "", WebAddresses: nil, WebPort: 0,
		},
	}
}

func TestRunRefusesWildcard(t *testing.T) {
	t.Parallel()

	addresses := make(chan string, 1)
	log := slog.New(listenerLog{slog.Default().Handler(), addresses})

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	err := Run("")(ctx, log, listenerConfig("0.0.0.0", ""))
	if !errors.Is(err, config.ErrBind) {
		t.Errorf("Run: %v, want ErrBind", err)
	}

	select {
	case address := <-addresses:
		t.Errorf("refused listener started on %s", address)
	default:
	}
}

// NATS can't use a folder that's a file, so it can't keep the stream.
func TestServerStartsWithoutStream(t *testing.T) {
	t.Parallel()

	state := stateFolder(t)
	requireOK(t, os.WriteFile(filepath.Join(state, "nats"), nil, 0o600))

	var logs bytes.Buffer

	addresses := make(chan string, 1)
	log := slog.New(listenerLog{slog.NewTextHandler(&logs, nil), addresses})
	cfg := listenerConfig("127.0.0.1", "")
	cfg.Folders.Store = state

	ctx, stop := context.WithCancel(t.Context())
	defer stop()

	done := make(chan error, 1)

	go func() { done <- Run("")(ctx, log, cfg) }()

	select {
	case address := <-addresses:
		status, _ := caller(t, "tcp", address)("GET /healthz", "")
		if status != http.StatusOK {
			t.Error("healthz:", status)
		}
	case err := <-done:
		t.Fatal("the server didn't start:", err)
	case <-time.After(time.Minute):
		t.Fatal("no listener")
	}

	stop()
	requireOK(t, <-done)

	if !strings.Contains(logs.String(), "fault=event-stream-unavailable") {
		t.Error("no report of the fault:", logs.String())
	}
}
