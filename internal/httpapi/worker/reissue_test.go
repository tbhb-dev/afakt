// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package worker_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	api "go.tbhb.dev/afakt/sdk/go/worker"
)

const (
	supervisorsOrigin = "https://workload-api.example.test:9441"
	heldInstance      = "workload_instance_01kc000000e008000000000001"
)

func reissuePath(instanceID string) string {
	return "/v1/workload-instances/" + instanceID + "/reissue"
}

// Each refusal of the records has its answer, a failure of them is a 503, and none
// of them comes with a token.
func TestReissueAnswers(t *testing.T) {
	t.Parallel()

	world := newStand(t)
	server := world.serve(world.deps())
	world.known(oldWorker)
	using := client(t, server, world.identity("/worker/"+oldWorker))

	for name, test := range map[string]struct {
		err  error
		path string
		body any
		want string
	}{
		"an older run": {
			err: workloads.ErrRunSuperseded, want: "409 RunSuperseded",
		},
		"an instance that has ended": {
			err: workloads.ErrInstanceEnded, want: "403 InstanceEnded",
		},
		"an instance of another worker": {
			err: workloads.ErrClaimRefused, want: "404 NotFound",
		},
		"a failure of the database": {
			err: errBroken, want: "503 DatabaseUnavailable",
		},
		"an ID that's none": {path: reissuePath("workload_instance_x"), want: "404 NotFound"},
		"an ID without its prefix": {
			path: reissuePath("01kc000000e008000000000001"), want: "404 NotFound",
		},
		"no run": {body: map[string]int{}, want: "400 InvalidRequest"},
		"a field of its own": {
			body: map[string]int{"run": 1, "number": 1}, want: "400 InvalidRequest",
		},
	} {
		world.mu.Lock()
		world.unvouched = test.err
		world.mu.Unlock()

		path, body := test.path, test.body
		if path == "" {
			path = reissuePath(heldInstance)
		}

		if body == nil {
			body = api.ReissueRequest{Run: 1}
		}

		got := world.send(using, http.MethodPost, server.URL+path, body)
		if got.String() != test.want || strings.Contains(string(got.body), "token.") {
			t.Errorf("%s: got %s %s, want %s", name, got, got.body, test.want)
		}
	}
}

// The token leaves only with its record, and the answer has where to take it.
func TestReissueRecordsTheToken(t *testing.T) {
	t.Parallel()

	world := newStand(t)
	server := world.serve(world.deps())
	world.known(oldWorker)
	using := client(t, server, world.identity("/worker/"+oldWorker))
	address := server.URL + reissuePath(heldInstance)

	world.noRecords = errors.New("the log is full")

	got := world.send(using, http.MethodPost, address, api.ReissueRequest{Run: 2})
	if got.String() != "503 AuditUnavailable" || strings.Contains(string(got.body), "token.") {
		t.Errorf("without a record: %s %s", got, got.body)
	}

	world.noRecords = nil
	got = world.send(using, http.MethodPost, address, api.ReissueRequest{Run: 2})

	var answered api.ReissueAnswer

	must(t, json.Unmarshal(got.body, &answered))

	if got.status != http.StatusOK || got.header.Get("Cache-Control") != "no-store" ||
		answered.WorkloadAPIOrigin != supervisorsOrigin || answered.ExpiresInSeconds != 900 ||
		!strings.HasPrefix(string(answered.Token), "token.workload_of_the_stand.3.workload-api.") {
		t.Errorf("got %s %s", got, got.body)
	}

	if len(world.reissued) != 1 || world.reissued[0].WorkerID != oldWorker ||
		world.reissued[0].InstanceID != heldInstance ||
		world.reissued[0].TokenJTI != "jti-of-the-stand" || world.reissued[0].Address == "" {
		t.Errorf("records: %+v", world.reissued)
	}
}
