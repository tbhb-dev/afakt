// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package worker_test

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/httpapi/worker"
	"go.tbhb.dev/afakt/internal/modules/workloads"
	api "go.tbhb.dev/afakt/sdk/go/worker"
)

const (
	supervisorsOrigin = "https://workload-api.example.test:9441"
	heldInstance      = "workload_instance_01kc000000e008000000000001"
	noAudit           = "503 AuditUnavailable"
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

	for name, test := range reissueCases() {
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

type reissueCase struct {
	err  error  //exhaustruct:optional
	path string //exhaustruct:optional
	body any    //exhaustruct:optional
	want string
}

func reissueCases() map[string]reissueCase {
	const (
		noInstance = "404 NotFound"
		badRequest = "400 InvalidRequest"
	)

	return map[string]reissueCase{
		"an older run": {err: workloads.ErrRunSuperseded, want: "409 RunSuperseded"},
		"an instance that has ended": {
			err: workloads.ErrInstanceEnded, want: "403 InstanceEnded",
		},
		"an instance of another worker": {err: workloads.ErrClaimRefused, want: noInstance},
		"a failure of the database":     {err: errBroken, want: "503 DatabaseUnavailable"},
		"an ID that's none": {
			path: reissuePath("workload_instance_x"), want: noInstance,
		},
		"an ID without its prefix": {
			path: reissuePath("01kc000000e008000000000001"), want: noInstance,
		},
		"no run":             {body: map[string]int{}, want: badRequest},
		"a field of its own": {body: map[string]int{"run": 1, "number": 1}, want: badRequest},
	}
}

// The token leaves only with its record.
func TestReissueWithoutItsRecord(t *testing.T) {
	t.Parallel()

	world := newStand(t)
	server := world.serve(world.deps())
	world.known(oldWorker)
	using := client(t, server, world.identity("/worker/"+oldWorker))

	world.noRecords = errBroken

	got := world.send(using, http.MethodPost, server.URL+reissuePath(heldInstance),
		api.ReissueRequest{Run: 2})
	if got.String() != noAudit || strings.Contains(string(got.body), "token.") {
		t.Errorf("without a record: %s %s", got, got.body)
	}
}

// The answer has where to take the token, and the record has what names it.
func TestReissueRecordsTheToken(t *testing.T) {
	t.Parallel()

	world := newStand(t)
	server := world.serve(world.deps())
	world.known(oldWorker)
	using := client(t, server, world.identity("/worker/"+oldWorker))

	got := world.send(using, http.MethodPost, server.URL+reissuePath(heldInstance),
		api.ReissueRequest{Run: 2})

	var answered api.ReissueAnswer

	must(t, json.Unmarshal(got.body, &answered))

	if got.status != http.StatusOK || got.header.Get("Cache-Control") != "no-store" ||
		answered.WorkloadAPIOrigin != supervisorsOrigin || answered.ExpiresInSeconds != 86400 ||
		!strings.HasPrefix(string(answered.Token), "token.workload_of_the_stand.3.workload-api.") {
		t.Errorf("got %s %s", got, got.body)
	}

	want := worker.Reissued{
		WorkerID: oldWorker, InstanceID: heldInstance, TokenJTI: "jti-of-the-stand",
		Address: "127.0.0.1",
	}
	if !slices.Equal(world.reissued, []worker.Reissued{want}) {
		t.Errorf("records: %+v", world.reissued)
	}
}
