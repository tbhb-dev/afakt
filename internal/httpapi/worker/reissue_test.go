// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package worker_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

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

type claimWorkloads struct{ worker.Workloads }

func (claimWorkloads) Claim(
	_ context.Context, claim workloads.Claim,
) (workloads.ClaimAnswer, error) {
	var answer workloads.ClaimAnswer

	answer.Receipt.Control, answer.Receipt.Run = 1, claim.Run
	answer.Receipt.ClaimedAt, answer.Receipt.Command = time.Now(), []string{"agent"}
	answer.Receipt.Stdin = true

	return answer, nil
}

func TestClaimAnswersWithLiveInput(t *testing.T) {
	t.Parallel()

	world := newStand(t)
	world.module = claimWorkloads{Workloads: nil}
	server := world.serve(world.deps())
	world.known(oldWorker)
	using := client(t, server, world.identity("/worker/"+oldWorker))
	path := "/v1/workload-instances/" + heldInstance + "/claim"
	got := world.send(using, http.MethodPost, server.URL+path,
		api.InstanceClaimRequest{Run: 2, Reservation: 3})

	if got.status != http.StatusOK || !bytes.Contains(got.body, []byte(`"stdin":true`)) ||
		bytes.Contains(got.body, []byte(`"stdinContent"`)) {
		t.Errorf("live input claim: %s %s", got, got.body)
	}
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

type patchWorkloads struct {
	err, refused error
	calls        int
	upload       workloads.PatchUpload
	body         []byte
}

func (p *patchWorkloads) AdmitPatch(context.Context, workloads.PatchUpload) error {
	return p.refused
}

func (p *patchWorkloads) StorePatch(
	_ context.Context, upload workloads.PatchUpload, body io.Reader,
) error {
	p.calls, p.upload = p.calls+1, upload
	p.body, _ = io.ReadAll(body)

	return p.err
}

func TestStorePatchRoute(t *testing.T) {
	t.Parallel()

	fake, world := new(patchWorkloads), newStand(t)
	world.patches = fake
	server := world.serve(world.deps())
	world.known(oldWorker)
	using := client(t, server, world.identity("/worker/"+oldWorker))

	const digest = "sha256:2cf24dba5fb0a30e26e83b2ac5b9e29e1b161e5c1fa7425e73043362938b9824"

	payload, big := []byte("hello"), make([]byte, workloads.MaxPatchSize+1)
	address := server.URL + "/v1/workload-instances/" + heldInstance +
		"/patch?run=2&reservation=3&digest=" + digest

	got := world.send(using, http.MethodPut, address, big)
	if got.String() != "413 RequestTooLarge" || fake.calls != 0 {
		t.Fatalf("over limit: got %s (calls=%d)", got, fake.calls)
	}

	// A run without changes sends an empty patch.
	got = world.send(using, http.MethodPut, address, []byte{})
	if got.String() != "200 " || len(fake.body) != 0 {
		t.Errorf("an empty patch: got %s %s", got, got.body)
	}

	for err, want := range map[error]string{
		nil: "200 ", workloads.ErrWorkloadNotFound: "404 NotFound",
		workloads.ErrContentDigest:           "400 ContentDigestMismatch",
		workloads.ErrPatchConflict:           "409 PatchConflict",
		workloads.ErrPatchRefused:            "409 PatchNotAccepted",
		workloads.ErrContentStoreUnavailable: "503 ContentStoreUnavailable",
		workloads.ErrContentStoreFull:        "507 ContentStoreFull",
	} {
		fake.err = err
		if got := world.send(using, http.MethodPut, address, payload); got.String() != want {
			t.Errorf("%v: got %s %s, want %s", err, got, got.body, want)
		}
	}

	claim := workloads.Claim{InstanceID: heldInstance, WorkerID: oldWorker, Run: 2, Reservation: 3}
	want := workloads.PatchUpload{Claim: claim, Digest: digest}

	if fake.upload != want || !bytes.Equal(fake.body, payload) {
		t.Errorf("got upload %+v body=%q", fake.upload, fake.body)
	}
}

type endWorkloads struct {
	worker.Workloads

	calls  int
	report workloads.EndReport
}

func (e *endWorkloads) ConfirmEnd(_ context.Context, report workloads.EndReport) error {
	e.calls, e.report = e.calls+1, report

	return nil
}

// A patch failure that a worker reports with an end reaches the module. One that the
// API doesn't list is refused, and the module gets nothing to store.
func TestEndRoutePatchFailure(t *testing.T) {
	t.Parallel()

	fake, world := new(endWorkloads), newStand(t)
	world.module = fake
	server := world.serve(world.deps())
	world.known(oldWorker)
	using := client(t, server, world.identity("/worker/"+oldWorker))
	address := server.URL + "/v1/workload-instances/" + heldInstance + "/end"
	report := api.InstanceEndReport{
		Run: 2, Reservation: 3, CreationMarker: true, PatchFailure: nil,
		Result: api.InstanceResult{
			ExitCode: new(0), Reason: nil, StartedAt: nil, FinishedAt: nil,
			Stdout: api.InstanceStreamResult{Size: 0, Missing: false},
			Stderr: api.InstanceStreamResult{Size: 0, Missing: false},
		},
	}

	// The module's own spelling of a failure isn't one of the API's.
	report.PatchFailure = new(api.InstanceEndReportPatchFailure("patch-too-large"))

	got := world.send(using, http.MethodPost, address, report)
	if got.String() != badRequest || fake.calls != 0 {
		t.Fatalf("unlisted: got %s %s (calls=%d)", got, got.body, fake.calls)
	}

	for sent, want := range map[api.InstanceEndReportPatchFailure]workloads.PatchFailure{
		api.InstanceEndReportPatchFailurePatchTooLarge: workloads.PatchTooLarge,
		api.InstanceEndReportPatchFailurePatchMissing:  workloads.PatchMissing,
	} {
		report.PatchFailure = &sent

		got = world.send(using, http.MethodPost, address, report)
		if got.status != http.StatusOK || fake.report.PatchFailure != want {
			t.Errorf("%s: got %s %s with %q", sent, got, got.body, fake.report.PatchFailure)
		}
	}
}
