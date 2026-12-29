// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package httpapi

import (
	"context"
	"encoding/json/v2"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/app/workers"
	"go.tbhb.dev/afakt/internal/domain/worker"
)

const (
	fixtureWorker = "worker_01kc000000e008000000000001"
	fixtureName   = "studio"
	fixtureRoute  = "/api/v1/workers/" + fixtureName

	// The codes of problems with a worker.
	noTag, staleTag, noWorker = "precondition-required", "revision-mismatch", "worker-not-found"
)

// workerFixture has one worker with every field, and fails with err.
type workerFixture struct{ err error }

func (f workerFixture) List(context.Context) ([]workers.Worker, error) {
	return []workers.Worker{f.worker()}, f.err
}

func (f workerFixture) Get(_ context.Context, ref string) (workers.Worker, error) {
	if ref != fixtureName && ref != fixtureWorker {
		var none workers.Worker

		return none, worker.ErrNotFound
	}

	return f.worker(), f.err
}

// Remove takes only what the view of the fixture says.
func (f workerFixture) Remove(
	_ context.Context, ref, identifier string, revision uint64, force bool,
) (worker.Removal, error) {
	var removed worker.Removal

	removed.ID, removed.Name = identifier, fixtureName
	if force {
		removed.Lost.Total = 1
	}

	switch {
	case ref != fixtureName && ref != fixtureWorker:
		return removed, worker.ErrNotFound
	case identifier != fixtureWorker || revision != 1:
		return removed, worker.ErrStale
	}

	return removed, f.err
}

func (f workerFixture) worker() workers.Worker {
	var one workers.Worker

	one.ID, one.Name, one.Version, one.Revision = fixtureWorker, fixtureName, "dev", 1
	one.OS, one.Architecture, one.Hypervisor = "macos", "arm64", "vz"
	one.Capacity = worker.Resources{CPUs: 12, MemoryBytes: 64 << 30, Workloads: 1}
	one.Allocatable = worker.Resources{CPUs: 12, MemoryBytes: 56 << 30, Workloads: 1}
	one.OverheadMemoryBytes = 512 << 20
	one.UserLabels = map[string]string{"network": "home", "os": "plan9"}
	one.ReportedAt = time.Date(2026, 12, 28, 21, 14, 10, 5, time.FixedZone("", 3600))
	one.Ready = worker.Condition{Status: "false", Reason: "VersionMismatch"}

	return one
}

// askWorkers sends a request to the worker routes, as the user with the ID uid on the
// socket, or over TCP without one.
func askWorkers(
	t *testing.T, service WorkerService, uid *int, method, target string,
) (int, string) {
	t.Helper()

	mux := http.NewServeMux()
	RegisterWorkers(mux, slog.New(slog.DiscardHandler), service, os.Geteuid())

	ctx := t.Context()
	if uid != nil {
		ctx = context.WithValue(ctx, callerKey{}, *uid)
	}

	recorder := httptest.NewRecorder()
	mux.ServeHTTP(recorder, httptest.NewRequestWithContext(ctx, method, target, nil))

	return recorder.Code, recorder.Body.String()
}

// workerRoutes are all the routes of workers, each as its method and its target.
func workerRoutes() [][2]string {
	return [][2]string{
		{http.MethodGet, "/api/v1/workers"},
		{http.MethodGet, fixtureRoute},
		{http.MethodDelete, fixtureRoute},
		{http.MethodPatch, fixtureRoute},
		{http.MethodPost, fixtureRoute + "/cordon"},
		{http.MethodPost, fixtureRoute + "/uncordon"},
	}
}

// Safety: another user and a TCP caller get 403, also on a server without the lock, and
// without the lock the owner gets 503. Neither reaches the service.
func TestWorkerRoutesRefused(t *testing.T) {
	t.Parallel()

	own, other := os.Geteuid(), os.Geteuid()+1

	for _, route := range workerRoutes() {
		for _, service := range []WorkerService{nil, untouched{t}} {
			for _, uid := range []*int{nil, &other} {
				status, body := askWorkers(t, service, uid, route[0], route[1])
				if status != http.StatusForbidden || !strings.Contains(body, `"not-allowed"`) {
					t.Errorf("%s %s by a stranger: %d %s", route[0], route[1], status, body)
				}
			}
		}

		status, body := askWorkers(t, nil, &own, route[0], route[1])
		if status != http.StatusServiceUnavailable ||
			!strings.Contains(body, `"code":"workers-unavailable"`) {
			t.Errorf("%s %s without the lock: %d %s", route[0], route[1], status, body)
		}
	}
}

// untouched fails the test if a route calls it.
type untouched struct{ t *testing.T }

func (u untouched) List(context.Context) ([]workers.Worker, error) {
	u.t.Error("a refused caller reached the table")

	return nil, nil
}

func (u untouched) Remove(
	context.Context, string, string, uint64, bool,
) (worker.Removal, error) {
	u.t.Error("a refused caller reached the table")

	var none worker.Removal

	return none, nil
}

func (u untouched) Get(context.Context, string) (workers.Worker, error) {
	u.t.Error("a refused caller reached the table")

	var none workers.Worker

	return none, nil
}

func TestWorkerList(t *testing.T) {
	t.Parallel()

	own := os.Geteuid()
	status, body := askWorkers(t, workerFixture{nil}, &own, http.MethodGet, "/api/v1/workers")

	const want = `{"workers":[{"id":"worker_01kc000000e008000000000001",` +
		`"labels":{"architecture":"arm64","hypervisor":"vz","network":"home","os":"macos"},` +
		`"name":"studio","spec":{"unschedulable":false},"status":{` +
		`"allocatable":{"cpus":12,"memory":"56GiB","workloads":1},` +
		`"capacity":{"cpus":12,"memory":"64GiB","workloads":1},` +
		`"conditions":[{"reason":"VersionMismatch","status":"false","type":"Ready"}],` +
		`"reported_at":"2026-12-28T20:14:10Z","version":"dev",` +
		`"workload_overhead":{"memory":"512MiB"}}}]}`

	if status != http.StatusOK || !sameJSON(t, body, want) {
		t.Errorf("got %d %s, want %s", status, body, want)
	}
}

func sameJSON(t *testing.T, got, want string) bool {
	t.Helper()

	var left, right any

	err := errors.Join(json.Unmarshal([]byte(got), &left), json.Unmarshal([]byte(want), &right))
	if err != nil {
		t.Fatal(err)
	}

	return reflect.DeepEqual(left, right)
}

func TestWorkerView(t *testing.T) {
	t.Parallel()

	own := os.Geteuid()
	mux := http.NewServeMux()
	RegisterWorkers(mux, slog.New(slog.DiscardHandler), workerFixture{nil}, own)

	for _, ref := range []string{fixtureName, fixtureWorker} {
		recorder := httptest.NewRecorder()
		ctx := context.WithValue(t.Context(), callerKey{}, own)
		request := httptest.NewRequestWithContext(ctx, http.MethodGet, "/api/v1/workers/"+ref, nil)
		mux.ServeHTTP(recorder, request)

		if tag := recorder.Header().Get("ETag"); recorder.Code != http.StatusOK ||
			tag != `"`+fixtureWorker+`:1"` || !strings.Contains(recorder.Body.String(), `"`+fixtureName+`"`) {
			t.Errorf("%s: %d %q %s", ref, recorder.Code, tag, recorder.Body)
		}
	}

	status, body := askWorkers(t, workerFixture{nil}, &own, http.MethodGet, "/api/v1/workers/gone")
	if status != http.StatusNotFound || !strings.Contains(body, `"code":"worker-not-found"`) {
		t.Errorf("an unknown worker: %d %s", status, body)
	}
}

// removal sends a DELETE as the server's own user, with these If-Match headers.
func removal(t *testing.T, target string, tags ...string) (int, string) {
	t.Helper()

	mux := http.NewServeMux()
	own := os.Geteuid()
	RegisterWorkers(mux, slog.New(slog.DiscardHandler), workerFixture{nil}, own)

	ctx := context.WithValue(t.Context(), callerKey{}, own)
	request := httptest.NewRequestWithContext(ctx, http.MethodDelete, target, nil)

	for _, tag := range tags {
		request.Header.Add("If-Match", tag)
	}

	recorder := httptest.NewRecorder()
	mux.ServeHTTP(recorder, request)

	return recorder.Code, recorder.Body.String()
}

// Safety: a removal needs the tag of this worker at this revision.
func TestWorkerRemoval(t *testing.T) {
	t.Parallel()

	const (
		route = "/api/v1/workers/" + fixtureName
		tag   = `"` + fixtureWorker + `:1"`
	)

	for _, test := range []struct {
		target, code string
		status       int
		tags         []string
	}{
		{route, `"total":0`, http.StatusOK, []string{tag}},
		{route + "?force=true", `"total":1`, http.StatusOK, []string{tag}},
		{route + "?force=false", badRequest, http.StatusBadRequest, []string{tag}},
		{route, noTag, http.StatusPreconditionRequired, nil},
		{
			route, staleTag, http.StatusPreconditionFailed,
			[]string{`"` + fixtureWorker + `:2"`},
		},
		{"/api/v1/workers/gone", noWorker, http.StatusNotFound, []string{tag}},
		{route, badRequest, http.StatusBadRequest, []string{"W/" + tag}},
		{route, badRequest, http.StatusBadRequest, []string{tag, tag}},
		{route + "?dry_run=true", badRequest, http.StatusBadRequest, []string{tag}},
	} {
		status, body := removal(t, test.target, test.tags...)
		if status != test.status || !strings.Contains(body, test.code) {
			t.Errorf("%s %q: %d %s, want %d %s",
				test.target, test.tags, status, body, test.status, test.code)
		}
	}
}

// A removal that the server refuses names the workloads and how many there are.
func TestWorkerRemovalWithWorkloads(t *testing.T) {
	t.Parallel()

	refused := &worker.HasWorkloadsError{Held: worker.Held{
		Workloads: []worker.HeldWorkload{{ID: "workload_1", Name: "build", State: "exited"}},
		Total:     3,
	}}
	mux := http.NewServeMux()
	own := os.Geteuid()
	RegisterWorkers(mux, slog.New(slog.DiscardHandler), workerFixture{refused}, own)

	ctx := context.WithValue(t.Context(), callerKey{}, own)
	request := httptest.NewRequestWithContext(ctx, http.MethodDelete,
		"/api/v1/workers/"+fixtureName, nil)
	request.Header.Set("If-Match", `"`+fixtureWorker+`:1"`)

	recorder := httptest.NewRecorder()
	mux.ServeHTTP(recorder, request)

	body := recorder.Body.String()
	if recorder.Code != http.StatusConflict ||
		recorder.Header().Get("Content-Type") != "application/problem+json" ||
		!strings.Contains(body, `"code":"worker-has-workloads"`) ||
		!strings.Contains(body, `"workloads":{"items":[{"id":"workload_1","name":"build",`+
			`"state":"exited"}],"total":3}`) {
		t.Errorf("got %d %s", recorder.Code, body)
	}
}
