// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package httpapi_test

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/inbound/httpapi"
)

// probe asks a server with these checks, which stops when the test ends.
func probe(t *testing.T, target string, checks httpapi.Checks) (int, http.Header, string) {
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

	status, header, body := probe(t, "GET /healthz", httpapi.Checks{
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

	checks := httpapi.Checks{"down": func(context.Context) bool { return false }}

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

// A service without a setting isn't asked, and the answer doesn't name it.
func TestEnable(t *testing.T) {
	t.Parallel()

	up := func(context.Context) bool { return true }
	checks := httpapi.Checks{}
	checks.Enable("configured", true, up)
	checks.Enable("absent", false, nil)

	status, _, body := probe(t, "GET /readyz", checks)
	if status != http.StatusOK || !strings.HasPrefix(body, `{"configured":true}`) {
		t.Errorf("got %d %s", status, body)
	}
}

func TestNotReadyWhileStopping(t *testing.T) {
	t.Parallel()

	service, stop := context.WithCancel(t.Context())
	stop()

	checks := httpapi.Checks{"up": func(context.Context) bool { return true }}
	response := httptest.NewRecorder()
	request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/readyz", nil)
	checks.Health(service, http.StatusServiceUnavailable)(response, request)

	if response.Code != http.StatusServiceUnavailable {
		t.Errorf("got %d %s", response.Code, response.Body)
	}
}

func TestReadiness(t *testing.T) {
	t.Parallel()

	for _, down := range []string{"temporal", "postgresql", "nats", ""} {
		checks := httpapi.Checks{}
		want := map[string]bool{}

		for _, name := range []string{"temporal", "postgresql", "nats"} {
			want[name] = name != down
			checks[name] = func(context.Context) bool { return name != down }
		}

		status := http.StatusOK
		if down != "" {
			status = http.StatusServiceUnavailable
		}

		response := httptest.NewRecorder()
		request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/readyz", nil)
		checks.Health(t.Context(), http.StatusServiceUnavailable)(response, request)

		var states map[string]bool

		err := json.Unmarshal(response.Body.Bytes(), &states)
		requireOK(t, err)

		if response.Code != status || !maps.Equal(states, want) {
			t.Fatalf("down %q: %d %v", down, response.Code, states)
		}
	}
}
