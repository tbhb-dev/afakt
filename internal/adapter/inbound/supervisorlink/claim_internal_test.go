// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisorlink

import (
	"encoding/json/v2"
	"errors"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/app/workers"
	"go.tbhb.dev/afakt/internal/domain/worker"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

// The codes that several routes of starts answer with.
const (
	codeNoWorkers  = "WorkersUnavailable"
	codeInvalid    = "InvalidRequest"
	codeNotFound   = "NotFound"
	codeNoDatabase = "DatabaseUnavailable"
)

const (
	claimBody   = `{"id":"` + partWorker + `","run":3,"reservation":4}`
	claimRouted = "POST /v1/starts/{id}/claim"
)

func TestClaimRoute(t *testing.T) {
	t.Parallel()

	claimedAt := time.Date(2026, 12, 29, 10, 0, 0, 5000, time.UTC)
	fake := new(startsFake)
	fake.answer.Receipt = worker.Receipt{
		Control: 7, Run: 3, ClaimedAt: claimedAt, Deadline: claimedAt.Add(time.Hour), Stopped: true,
	}
	post := func(starts workers.Starts, body string) (int, string) {
		return postTo(t, claimRouted, claim(quiet(), starts, time.Minute), body)
	}

	status, body := post(fake, claimBody)
	want := `{"receipt":{"claimedAt":"2026-12-29T10:00:00.000005Z","control":7,` +
		`"deadline":"2026-12-29T11:00:00.000005Z","run":3,"stopped":true}}`

	if status != http.StatusOK || !sameMembers(t, body, want) || fake.claimed != (worker.Claim{
		StartID: partStart, WorkerID: partWorker, Run: 3, Reservation: 4,
	}) {
		t.Errorf("got %d %s for %+v", status, body, fake.claimed)
	}

	fake.answer.Ended = &worker.Disposition{Outcome: "failed", Reason: "no-worker-fits"}
	if _, body = post(fake, claimBody); !sameMembers(t, body,
		`{"ended":{"outcome":"Failed","reason":"NoWorkerFits"}}`) {
		t.Errorf("an ended start got %s", body)
	}

	for _, row := range []struct {
		starts workers.Starts
		body   string
		err    error
		status int
		code   string
	}{
		{nil, claimBody, nil, http.StatusServiceUnavailable, codeNoWorkers},
		{fake, `{"id":"x"}`, nil, http.StatusBadRequest, codeInvalid},
		{fake, claimBody, worker.ErrClaimRefused, http.StatusConflict, "ClaimNotAccepted"},
		{fake, claimBody, workload.ErrNotFound, http.StatusNotFound, codeNotFound},
	} {
		fake.err = row.err

		status, body = post(row.starts, row.body)
		if status != row.status || !strings.Contains(body, `"code":"`+row.code+`"`) ||
			strings.Contains(body, "receipt") {
			t.Errorf("%s: got %d %s", row.code, status, body)
		}
	}
}

// sameMembers says whether two JSON documents have the same values.
func sameMembers(t *testing.T, got, want string) bool {
	t.Helper()

	var left, right any

	err := errors.Join(json.Unmarshal([]byte(got), &left), json.Unmarshal([]byte(want), &right))
	if err != nil {
		t.Errorf("%s: %v", got, err)
	}

	return reflect.DeepEqual(left, right)
}

func TestRefusalRoute(t *testing.T) {
	t.Parallel()

	const (
		routed = "POST /v1/starts/{id}/refusal"
		body   = `{"id":"` + partWorker + `","run":3,"reservation":4,"reason":"DiskFull",` +
			`"message":"no space"}`
	)

	fake := new(startsFake)
	post := func(body string) (int, string) {
		return postTo(t, routed, refusal(quiet(), fake, time.Minute), body)
	}
	want := worker.Refusal{
		StartID: partStart, WorkerID: partWorker, Run: 3, Reservation: 4,
		Reason: "disk-full", Message: "no space",
	}

	if status, answer := post(body); status != http.StatusOK || fake.refused != want {
		t.Errorf("got %d %s for %+v", status, answer, fake.refused)
	}

	for _, invalid := range []string{
		`{"id":"` + partWorker + `","run":3,"reservation":4}`,
		strings.Replace(body, "DiskFull", "Disk full", 1),
		strings.Replace(body, "DiskFull", "disk-full", 1), // The old spelling.
		// Its hyphens make the word too long for the database.
		strings.Replace(body, "DiskFull", strings.Repeat("Ab", 31), 1),
		strings.Replace(body, "no space", strings.Repeat("x", 201), 1),
	} {
		if status, answer := post(invalid); status != http.StatusBadRequest {
			t.Errorf("%s: got %d %s", invalid, status, answer)
		}
	}

	fake.err = worker.ErrClaimRefused

	if status, answer := post(body); status != http.StatusConflict ||
		!strings.Contains(answer, `"code":"RefusalNotAccepted"`) {
		t.Errorf("after a claim: got %d %s", status, answer)
	}
}
