// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package httpapi_test

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/inbound/health"
	"go.tbhb.dev/afakt/internal/adapter/inbound/httpapi"
)

// probe asks a server with these checks, which stops when the test ends.
func probe(t *testing.T, target string, checks health.Checks) (int, http.Header, string) {
	t.Helper()

	var lc net.ListenConfig

	listener, err := lc.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)

		return 0, nil, ""
	}

	mux, done := http.NewServeMux(), make(chan error, 1)
	httpapi.RegisterAPI(t.Context(), mux, checks)

	go func() {
		log := slog.New(slog.DiscardHandler)
		done <- httpapi.ServeListener(t.Context(), log, listener, mux, checks)
	}()

	t.Cleanup(func() { requireOK(t, <-done) })

	var dialer net.Dialer

	conn, err := dialer.DialContext(t.Context(), "tcp", listener.Addr().String())
	if err != nil {
		t.Fatal(err)

		return 0, nil, ""
	}

	requireOK(t, conn.SetDeadline(time.Now().Add(4*time.Second)))

	return send(conn, target, 0, "")
}

func TestHealthzAsksNobody(t *testing.T) {
	t.Parallel()

	var asked atomic.Bool

	status, header, body := probe(t, "GET /healthz", health.Checks{
		"blocked": func(context.Context) bool {
			asked.Store(true)
			<-t.Context().Done()

			return false
		},
	})

	want := fmt.Sprintf(`{"status":"ok","pid":%d}`, os.Getpid())
	if status != http.StatusOK || header.Get("Content-Type") != "application/json" ||
		!strings.HasPrefix(body, want) || asked.Load() {
		t.Errorf("got %d %v %s, asked a check: %t", status, header, body, asked.Load())
	}
}

func TestFailedCheck(t *testing.T) {
	t.Parallel()

	checks := health.Checks{"down": func(context.Context) bool { return false }}

	for target, want := range map[string]int{
		"GET /readyz":        http.StatusServiceUnavailable,
		"GET /api/v1/health": http.StatusOK,
	} {
		status, _, body := probe(t, target, checks)
		if status != want || !strings.HasPrefix(body, `{"down":false}`) {
			t.Errorf("%s: got %d %s, want %d", target, status, body, want)
		}
	}
}
