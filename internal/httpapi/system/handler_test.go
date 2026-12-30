// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package system_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"math"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/httpapi/system"
	"go.tbhb.dev/afakt/internal/platform/health"
	sdk "go.tbhb.dev/afakt/sdk/go/system"
)

const (
	version = "v1.2.3"
	// What a failed check says, which no answer may have.
	failure = "database at db.internal refused"
	// What GET /api/v1/system/version answers.
	versionBody = `{"version":"v1.2.3"}`
)

var errCheck = errors.New(failure)

type running int

func (r running) Running() int { return int(r) }

func says(ready bool, err error) health.Readiness {
	return func(context.Context) (bool, error) { return ready, err }
}

func deps(ready health.Readiness, log io.Writer) system.Deps {
	return system.Deps{
		Log: slog.New(slog.NewTextHandler(log, nil)), Ready: ready, Version: version, PID: 42,
		Requests: running(7),
	}
}

func handler(t *testing.T, d system.Deps) *system.Handler {
	t.Helper()

	made, err := system.New(d)
	if err != nil {
		panic(err) // nilaway doesn't see that t.Fatal ends the test
	}

	return made
}

// serve starts a server of the routes from RegisterHTTP.
func serve(t *testing.T, d system.Deps) *httptest.Server {
	t.Helper()

	mux := http.NewServeMux()
	handler(t, d).RegisterHTTP(mux)

	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)

	return server
}

func client(t *testing.T, server *httptest.Server) *sdk.ClientWithResponses {
	t.Helper()

	made, err := sdk.NewClientWithResponses(server.URL, sdk.WithHTTPClient(server.Client()))
	if err != nil {
		panic(err) // nilaway doesn't see that t.Fatal ends the test
	}

	return made
}

// Safety: the health is Ok only when the program is ready.
func TestClientGetsHealth(t *testing.T) {
	t.Parallel()

	for ready, want := range map[bool]sdk.HealthStatus{
		true: sdk.HealthStatusOk, false: sdk.HealthStatusFailing,
	} {
		server := serve(t, deps(says(ready, nil), io.Discard))

		answer, err := client(t, server).GetHealthWithResponse(t.Context())
		if err != nil || answer.JSON200 == nil || answer.JSON200.Status != want {
			t.Errorf("ready %v: %v, %v", ready, answer, err)
		}
	}
}

func TestClientGetsVersionAndStatus(t *testing.T) {
	t.Parallel()

	api := client(t, serve(t, deps(says(true, nil), io.Discard)))

	got, err := api.GetVersionWithResponse(t.Context())
	if err != nil || got.JSON200 == nil || got.JSON200.Version != version {
		t.Errorf("version: %v, %v", got, err)
	}

	status, err := api.GetStatusWithResponse(t.Context())
	want := sdk.ServerStatus{Version: version, Pid: 42, Requests: 7}

	if err != nil || status.JSON200 == nil || *status.JSON200 != want {
		t.Errorf("status: %v, %v", status, err)
	}
}

// Safety: a client gets a problem document for a failure, without the text of its error.
func TestClientGetsProblem(t *testing.T) {
	t.Parallel()

	var log bytes.Buffer

	server := serve(t, deps(says(false, errCheck), &log))

	answer, err := client(t, server).GetHealthWithResponse(t.Context())
	if err != nil {
		panic(err) // nilaway doesn't see that t.Fatal ends the test
	}

	problem := answer.ApplicationproblemJSONDefault
	if problem == nil || answer.StatusCode() != http.StatusInternalServerError ||
		problem.Code != "InternalError" {
		t.Fatalf("answer %d: %s", answer.StatusCode(), answer.Body)
	}

	if strings.Contains(string(answer.Body), failure) {
		t.Errorf("the answer has the error: %s", answer.Body)
	}

	server.Close() // The log is complete once the handler has returned.

	if !strings.Contains(log.String(), failure) {
		t.Errorf("the log doesn't have the error: %s", log.String())
	}
}

// A caller who leaves before the checks answer gets nothing and causes no log line, as with
// /healthz and /readyz.
func TestCallerWhoLeaves(t *testing.T) {
	t.Parallel()

	var log bytes.Buffer

	mux := http.NewServeMux()
	handler(t, deps(func(ctx context.Context) (bool, error) {
		return false, fmt.Errorf("health checks: %w", ctx.Err())
	}, &log)).RegisterHTTP(mux)

	gone, leave := context.WithCancel(t.Context())
	leave()

	answer := httptest.NewRecorder()
	mux.ServeHTTP(answer, httptest.NewRequestWithContext(
		gone, http.MethodGet, "/api/v1/system/health", nil,
	))

	if answer.Body.Len() != 0 || log.Len() != 0 {
		t.Errorf("answer %d %q, log %q", answer.Code, answer.Body, log.String())
	}
}

// Safety: the routes that anybody can call say nothing about the computer.
func TestOpenAnswersHaveNothingElse(t *testing.T) {
	t.Parallel()

	server := serve(t, deps(says(false, nil), io.Discard))

	for path, want := range map[string]string{
		"/api/v1/system/health":  `{"status":"Failing"}`,
		"/api/v1/system/version": versionBody,
	} {
		request, err := http.NewRequestWithContext(
			t.Context(), http.MethodGet, server.URL+path, nil,
		)
		if err != nil {
			t.Fatal(err)
		}

		answer, err := server.Client().Do(request)
		if err != nil {
			panic(err) // nilaway doesn't see that t.Fatal ends the test
		}

		body, err := io.ReadAll(answer.Body)

		err = errors.Join(err, answer.Body.Close())
		if err != nil {
			t.Fatal(err)
		}

		if got := strings.TrimSpace(string(body)); got != want {
			t.Errorf("%s: %s, want %s", path, got, want)
		}
	}
}

// registry stands in for the module web.
type registry struct {
	routes map[string]http.Handler
	err    error
}

func (r *registry) Handle(pattern string, handler http.Handler) error {
	r.routes[pattern] = handler

	return r.err
}

// Safety: a browser gets the health and the version, and never the status.
func TestRegisterWeb(t *testing.T) {
	t.Parallel()

	routes := &registry{routes: map[string]http.Handler{}, err: nil}

	err := handler(t, deps(says(true, nil), io.Discard)).RegisterWeb(routes)
	if err != nil {
		t.Fatal(err)
	}

	bodies := map[string]string{
		"GET /api/v1/system/health":  `{"status":"Ok"}`,
		"GET /api/v1/system/version": versionBody,
	}
	if got := slices.Sorted(maps.Keys(routes.routes)); !slices.Equal(got,
		slices.Sorted(maps.Keys(bodies))) {
		t.Fatalf("registered %q", got)
	}

	for pattern, route := range routes.routes {
		method, path, _ := strings.Cut(pattern, " ")
		answer := httptest.NewRecorder()
		route.ServeHTTP(answer, httptest.NewRequestWithContext(t.Context(), method, path, nil))

		if got := strings.TrimSpace(answer.Body.String()); answer.Code != http.StatusOK ||
			got != bodies[pattern] {
			t.Errorf("%s: %d %s", pattern, answer.Code, got)
		}
	}
}

func TestRegisterWebReturnsRegistryError(t *testing.T) {
	t.Parallel()

	routes := &registry{routes: map[string]http.Handler{}, err: errCheck}

	err := handler(t, deps(says(true, nil), io.Discard)).RegisterWeb(routes)
	if !errors.Is(err, errCheck) {
		t.Fatalf("err = %v", err)
	}
}

// The highest process ID that the schema of ServerStatus allows is still good.
func TestNewTakesHighestProcessID(t *testing.T) {
	t.Parallel()

	d := deps(says(true, nil), io.Discard)
	d.PID = math.MaxUint32

	handler(t, d)
}

func TestNewRefusesMissingDeps(t *testing.T) {
	t.Parallel()

	for name, spoil := range map[string]func(*system.Deps){
		"log":             func(d *system.Deps) { d.Log = nil },
		"readiness":       func(d *system.Deps) { d.Ready = nil },
		"version":         func(d *system.Deps) { d.Version = "" },
		"long version":    func(d *system.Deps) { d.Version = strings.Repeat("v", 129) },
		"process ID":      func(d *system.Deps) { d.PID = 0 },
		"high process ID": func(d *system.Deps) { d.PID = math.MaxUint32 + 1 },
		"requests":        func(d *system.Deps) { d.Requests = nil },
	} {
		d := deps(says(true, nil), io.Discard)
		spoil(&d)

		made, err := system.New(d)
		if err == nil || made != nil {
			t.Errorf("New took Deps without a good %s", name)
		}
	}
}
