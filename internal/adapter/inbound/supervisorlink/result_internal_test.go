// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisorlink

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/app/workers"
	"go.tbhb.dev/afakt/internal/domain/worker"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

const (
	outcomeBody = `{"id":"` + partWorker + `","run":3,"reservation":4,"result":{"exitCode":255,
		"startedAt":"2026-12-02T01:00:00Z","finishedAt":"2026-12-02T02:00:00Z",
		"stdout":{"size":9,"missing":false},"stderr":{"size":0,"missing":true}}}`
	outcomeRoute = "POST /v1/starts/{id}/outcome"
)

// startsFake answers each message with err, and keeps what it got.
type startsFake struct {
	workers.Starts

	outcome worker.OutcomeReport
	end     worker.EndReport
	claimed worker.Claim
	answer  worker.ClaimAnswer
	needs   worker.Preparation
	refused worker.Refusal
	err     error
}

func (s *startsFake) Refuse(_ context.Context, refused worker.Refusal) error {
	s.refused = refused

	return s.err
}

func (s *startsFake) Preparation(context.Context, worker.Claim) (worker.Preparation, error) {
	if s.err != nil {
		return worker.Preparation{}, s.err
	}

	return s.needs, nil
}

func (s *startsFake) ConfirmEnd(_ context.Context, report worker.EndReport) error {
	s.end = report

	return s.err
}

func (s *startsFake) Claim(_ context.Context, claim worker.Claim) (worker.ClaimAnswer, error) {
	s.claimed = claim

	return s.answer, s.err
}

func (s *startsFake) RecordOutcome(_ context.Context, report worker.OutcomeReport) error {
	s.outcome = report

	return s.err
}

// postTo sends a body about a start to one route, and returns the answer.
func postTo(
	t *testing.T, pattern string, handler http.Handler, body string,
) (int, string) {
	t.Helper()

	mux := http.NewServeMux()
	mux.Handle(pattern, handler)

	path := strings.Replace(strings.TrimPrefix(pattern, "POST "), "{id}", partStart, 1)
	recorder := httptest.NewRecorder()
	mux.ServeHTTP(recorder, httptest.NewRequestWithContext(t.Context(), http.MethodPost, path,
		strings.NewReader(body)))

	return recorder.Code, recorder.Body.String()
}

func quiet() *slog.Logger { return slog.New(slog.DiscardHandler) }

func TestOutcomeRoute(t *testing.T) {
	t.Parallel()

	fake := new(startsFake)
	post := func(starts workers.Starts, body string) (int, string) {
		return postTo(t, outcomeRoute, outcome(quiet(), starts, time.Minute), body)
	}

	var want worker.OutcomeReport

	want.StartID, want.WorkerID, want.Run, want.Reservation = partStart, partWorker, 3, 4
	want.Result = worker.Result{
		ExitCode: new(255), Reason: "",
		StartedAt:  time.Date(2026, 12, 2, 1, 0, 0, 0, time.UTC),
		FinishedAt: time.Date(2026, 12, 2, 2, 0, 0, 0, time.UTC),
		Stdout:     worker.ResultStream{Size: 9, Missing: false},
		Stderr:     worker.ResultStream{Size: 0, Missing: true},
	}

	code, body := post(fake, outcomeBody)
	if code != http.StatusOK || body != "{}" || !reflect.DeepEqual(fake.outcome, want) {
		t.Errorf("got %d %s for %+v", code, body, fake.outcome)
	}

	for code, row := range map[string]struct {
		status int
		err    error
	}{
		codeNotFound:         {http.StatusNotFound, workload.ErrNotFound},
		"OutcomeNotAccepted": {http.StatusConflict, worker.ErrClaimRefused},
		codeNoDatabase:       {http.StatusServiceUnavailable, context.DeadlineExceeded},
	} {
		fake.err = row.err
		checkRefused(t, row.status, code, func() (int, string) { return post(fake, outcomeBody) })
	}

	// A server without the lock of its database.
	checkRefused(t, http.StatusServiceUnavailable, codeNoWorkers,
		func() (int, string) { return post(nil, outcomeBody) })
}

// An exit code goes from 0 to 255. A result has a code or a reason, and a
// finished time only with a started one.
func TestOutcomeRefusals(t *testing.T) {
	t.Parallel()

	const (
		bad  = http.StatusBadRequest
		code = `"exitCode":255`
	)

	fake := new(startsFake)

	for name, change := range map[string][2]string{
		"a code below the range":    {code, `"exitCode":-1`},
		"a code above the range":    {code, `"exitCode":256`},
		"neither code nor reason":   {code + ",", ""},
		"an end without a start":    {`"startedAt":"2026-12-02T01:00:00Z",`, ""},
		"an unknown field":          {`"run":3`, `"run":3,"extra":1`},
		"another kind of worker":    {partWorker, partStart},
		"an empty reason":           {code, `"reason":""`},
		"a reason as it was":        {code, `"reason":"deadline-exceeded"`},
		"a reason too long to keep": {code, `"reason":"` + strings.Repeat("Ab", 31) + `"`},
		"a time that isn't a time":  {`2026-12-02T02:00:00Z`, "later"},
		"a negative size":           {`"size":9`, `"size":-9`},
		"a body beyond the limit":   {`"run":3`, `"run":3` + strings.Repeat(" ", reportLimit)},
	} {
		body := strings.Replace(outcomeBody, change[0], change[1], 1)

		status, _ := postTo(t, outcomeRoute, outcome(quiet(), fake, time.Minute), body)
		if status != bad {
			t.Errorf("%s: got %d", name, status)
		}
	}

	if fake.outcome.StartID != "" {
		t.Errorf("a refused message got through: %+v", fake.outcome)
	}
}

// The end has what the outcome has, and says whether a marker for the creation
// existed.
func TestEndRoute(t *testing.T) {
	t.Parallel()

	const route = "POST /v1/starts/{id}/end"

	body := strings.Replace(outcomeBody, `"run":3`, `"run":3,"creationMarker":true`, 1)
	fake := new(startsFake)
	post := func(body string) (int, string) {
		return postTo(t, route, end(quiet(), fake, time.Minute), body)
	}

	code, answer := post(body)
	if code != http.StatusOK || answer != "{}" || !fake.end.CreationMarker ||
		fake.end.Reservation != 4 || fake.end.Result.Stdout.Size != 9 {
		t.Errorf("got %d %s for %+v", code, answer, fake.end)
	}

	// An outcome isn't an end, and a sender without the claim gets another answer.

	status, _ := post(outcomeBody)
	assertRefusal(t, status)

	fake.err = worker.ErrClaimRefused

	checkRefused(t, http.StatusConflict, "EndNotAccepted", func() (int, string) {
		return post(body)
	})
}
