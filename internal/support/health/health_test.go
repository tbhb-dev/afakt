// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package health_test

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/support/health"
)

// A service without a setting isn't asked, and the answer doesn't name it.
func TestEnable(t *testing.T) {
	t.Parallel()

	up := func(context.Context) bool { return true }
	checks := health.Checks{}
	checks.Enable("configured", true, up)
	checks.Enable("absent", false, nil)

	response := httptest.NewRecorder()
	request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/readyz", nil)
	health.Handler(t.Context(), http.NotFoundHandler(), checks).ServeHTTP(response, request)

	body := response.Body.String()
	if response.Code != http.StatusOK || !strings.HasPrefix(body, `{"configured":true}`) {
		t.Errorf("got %d %s", response.Code, body)
	}
}

func TestNotReadyWhileStopping(t *testing.T) {
	t.Parallel()

	service, stop := context.WithCancel(t.Context())
	stop()

	checks := health.Checks{"up": func(context.Context) bool { return true }}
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
		checks := health.Checks{}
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
		if err != nil {
			t.Fatal(err)
		}

		if response.Code != status || !maps.Equal(states, want) {
			t.Fatalf("down %q: %d %v", down, response.Code, states)
		}
	}
}

// logged passes on the address that Serve logs once it listens.
type logged struct {
	slog.Handler

	address chan string
}

func (l logged) Handle(_ context.Context, record slog.Record) error {
	record.Attrs(func(attr slog.Attr) bool {
		if attr.Key == "address" {
			l.address <- attr.Value.String()
		}

		return true
	})

	return nil
}

func (logged) Enabled(context.Context, slog.Level) bool { return true }

// status returns the status of the answer to a GET of address. Each request has a
// connection of its own, because a spare one would hold up the end of the server.
func status(ctx context.Context, t *testing.T, address string) int {
	t.Helper()

	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil || request == nil {
		t.Fatal(err)

		return 0 // for nilaway, which doesn't see that Fatal ends the test
	}

	request.Close = true

	answer, err := http.DefaultClient.Do(request)
	if err != nil || answer == nil {
		t.Fatal(err)

		return 0 // for nilaway, as above
	}

	_ = answer.Body.Close()

	return answer.StatusCode
}

// A worker answers only the two probes, and a second one can't have its port.
func TestServe(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	log := logged{slog.DiscardHandler, make(chan string, 1)}
	ended := make(chan error, 1)

	go func() { ended <- health.Serve(ctx, slog.New(log), 0) }()

	address := <-log.address

	for path, want := range map[string]int{
		"/healthz": http.StatusOK, "/readyz": http.StatusOK,
		"/": http.StatusNotFound, "/api/v1/health": http.StatusNotFound,
	} {
		if got := status(ctx, t, "http://"+address+path); got != want {
			t.Errorf("%s: %d, want %d", path, got, want)
		}
	}

	_, text, _ := strings.Cut(address, ":")

	port, err := strconv.ParseUint(text, 10, 16)
	if err != nil {
		t.Fatal(err)
	}

	err = health.Serve(ctx, slog.New(slog.DiscardHandler), uint16(port))
	if err == nil || !strings.HasPrefix(err.Error(), "listen on port "+text) {
		t.Errorf("on a port in use: %v", err)
	}

	cancel()

	err = <-ended
	if err != nil && !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
