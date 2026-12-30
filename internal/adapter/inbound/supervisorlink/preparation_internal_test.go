// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisorlink

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/app/workers"
	"go.tbhb.dev/afakt/internal/domain/worker"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

const preparationRouted = "GET /v1/starts/{id}/preparation"

// get asks one route about the start, with this query.
func get(t *testing.T, pattern string, handler http.Handler, query string) (int, string) {
	t.Helper()

	mux := http.NewServeMux()
	mux.Handle(pattern, handler)

	path := strings.Replace(strings.TrimPrefix(pattern, "GET "), "{id}", partStart, 1)
	recorder := httptest.NewRecorder()
	mux.ServeHTTP(recorder, httptest.NewRequestWithContext(t.Context(), http.MethodGet,
		path+"?"+query, nil))

	return recorder.Code, recorder.Body.String()
}

const claimQuery = "id=" + partWorker + "&run=3&reservation=4"

// The answer is compared as a whole, so that nothing else can slip into it.
func TestPreparationRoute(t *testing.T) {
	t.Parallel()

	fake := new(startsFake)
	fake.needs = worker.Preparation{
		WorkloadID: "workload_01kc000000e008000000000001", Image: "example.test/tools:1",
		ImageDigest: workload.Digest(nil), VCPUs: 4, Memory: "8GiB",
		WorkspaceBytes: 0, ScratchBytes: 0,
	}

	var logged strings.Builder

	log := slog.New(slog.NewTextHandler(&logged, nil))
	ask := func(starts workers.Starts, query string) (int, string) {
		return get(t, preparationRouted, preparation(log, starts, time.Minute), query)
	}

	status, body := ask(fake, claimQuery)
	want := `{"workloadID":"workload_01kc000000e008000000000001",` +
		`"image":"example.test/tools:1","imageDigest":"` + workload.Digest(
		nil,
	) + `",` +
		`"resources":{"vcpus":4,"memory":"8GiB"},"disks":[` +
		`{"name":"workspace","size":"32GiB"},{"name":"scratch","size":"64GiB"}]}`

	if status != http.StatusOK || !sameMembers(t, body, want) {
		t.Errorf("got %d %s, want %s", status, body, want)
	}

	for _, row := range []struct {
		starts workers.Starts
		query  string
		err    error
		status int
		code   string
	}{
		{nil, claimQuery, nil, http.StatusServiceUnavailable, codeNoWorkers},
		{fake, claimQuery + "&run=4", nil, http.StatusBadRequest, codeInvalid},
		{fake, "id=" + partWorker + "&run=3", nil, http.StatusBadRequest, codeInvalid},
		{fake, claimQuery, worker.ErrImageNotResolved, http.StatusConflict, "image-not-resolved"},
		{fake, claimQuery, worker.ErrClaimRefused, http.StatusConflict, "preparation-not-accepted"},
		{fake, claimQuery, workload.ErrNotFound, http.StatusNotFound, codeNotFound},
	} {
		fake.err = row.err

		status, body = ask(row.starts, row.query)
		if status != row.status || !strings.Contains(body, `"code":"`+row.code+`"`) ||
			strings.Contains(body, "example.test") {
			t.Errorf("%s: got %d %s", row.code, status, body)
		}
	}

	if strings.Contains(logged.String(), "example.test") {
		t.Errorf("the log has the image: %s", logged.String())
	}
}
