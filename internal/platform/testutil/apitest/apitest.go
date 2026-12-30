// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package apitest serves the routes of a handler on a Unix socket, as afakt-server does,
// for the SDK's client.
package apitest

import (
	"context"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"go.tbhb.dev/afakt/internal/platform/httpserver"
	sdk "go.tbhb.dev/afakt/sdk/go"
)

// Log keeps a server's log, which a test can read while the server still writes to it.
type Log struct {
	mu   sync.Mutex
	text strings.Builder
}

// Write adds to the log.
func (l *Log) Write(line []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	_, _ = l.text.Write(line) // A strings.Builder never returns an error.

	return len(line), nil
}

// String is the log so far.
func (l *Log) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()

	return l.text.String()
}

// Logger writes to the log.
func (l *Log) Logger() *slog.Logger { return slog.New(slog.NewTextHandler(l, nil)) }

// Serve answers the routes of mux until the test ends, on a Unix socket of an
// [httpserver.Server] with these options. It returns a client of the socket.
func Serve(
	tb testing.TB, log *slog.Logger, mux *http.ServeMux, options httpserver.Options,
) *sdk.Client {
	tb.Helper()

	// A socket's path has a short limit, which a test's own folder can pass.
	folder, err := shortFolder()
	if err != nil {
		tb.Fatal(err)
	}

	options.Socket = filepath.Join(folder, "s")
	server := httpserver.New(log, mux, options)

	ctx, stop := context.WithCancel(context.WithoutCancel(tb.Context()))

	err = server.Start(ctx)
	if err != nil {
		stop()
		tb.Fatal(err)
	}

	done := make(chan error, 1)
	go func() { done <- server.Run(ctx) }()

	tb.Cleanup(func() {
		stop()

		err := <-done
		if err != nil {
			tb.Error(err)
		}

		_ = os.RemoveAll(folder)
	})

	client, err := sdk.New(sdk.Config{
		Address:   "",
		Socket:    options.Socket,
		CheckPeer: func(*net.UnixConn) error { return nil },
		Timeout:   0,
		MaxAnswer: 0,
	})
	if err != nil {
		tb.Fatal(err)
	}

	return client
}

func shortFolder() (string, error) { return os.MkdirTemp("/tmp", "api") }
