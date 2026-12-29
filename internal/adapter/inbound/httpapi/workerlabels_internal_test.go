// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package httpapi

import (
	"context"
	"encoding/json/v2"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"

	serverv1 "go.tbhb.dev/afakt/api/server/v1"
	"go.tbhb.dev/afakt/internal/app/workers"
	"go.tbhb.dev/afakt/internal/domain/worker"
	"go.tbhb.dev/afakt/internal/support/wirecheck"
)

const fixtureTag = `"` + fixtureWorker + `:1"`

// Label changes the fixture's labels as the service does, and answers at revision 2.
func (f workerFixture) Label(
	_ context.Context, ref, identifier string, revision uint64, changes []worker.LabelChange,
) (workers.Worker, error) {
	var none workers.Worker

	switch {
	case ref != fixtureName && ref != fixtureWorker:
		return none, worker.ErrNotFound
	case identifier != fixtureWorker || revision != 1:
		return none, worker.ErrStale
	}

	one := f.worker()

	labels, err := worker.ChangeLabels(one.UserLabels, changes)
	if err != nil {
		return none, err
	}

	one.UserLabels, one.Revision = labels, 2

	return one, f.err
}

// Cordon marks the fixture's worker, which is open, and answers at revision 2 if that
// changes it.
func (f workerFixture) Cordon(
	_ context.Context, ref, identifier string, revision uint64, unschedulable bool,
) (workers.Worker, error) {
	var none workers.Worker

	switch {
	case ref != fixtureName && ref != fixtureWorker:
		return none, worker.ErrNotFound
	case identifier != fixtureWorker || revision != 1:
		return none, worker.ErrStale
	}

	one := f.worker()
	if unschedulable {
		one.Unschedulable, one.Revision = true, 2
	}

	return one, f.err
}

func (u untouched) Cordon(
	context.Context, string, string, uint64, bool,
) (workers.Worker, error) {
	u.t.Error("a refused caller reached the table")

	var none workers.Worker

	return none, nil
}

func (u untouched) Label(
	context.Context, string, string, uint64, []worker.LabelChange,
) (workers.Worker, error) {
	u.t.Error("a refused caller reached the table")

	var none workers.Worker

	return none, nil
}

// change sends a request with a body as the server's own user, with these If-Match
// headers, and returns the status, the ETag and the body of the answer.
func change(
	t *testing.T, service WorkerService, method, target, body string, tags ...string,
) (int, string, string) {
	t.Helper()

	mux := http.NewServeMux()
	own := os.Geteuid()
	RegisterWorkers(mux, slog.New(slog.DiscardHandler), service, own)

	ctx := context.WithValue(t.Context(), callerKey{}, own)
	request := httptest.NewRequestWithContext(ctx, method, target, strings.NewReader(body))

	for _, tag := range tags {
		request.Header.Add("If-Match", tag)
	}

	recorder := httptest.NewRecorder()
	mux.ServeHTTP(recorder, request)

	return recorder.Code, recorder.Header().Get("ETag"), recorder.Body.String()
}

// operations returns a patch that adds this many labels.
func operations(count int) string {
	all := make([]string, 0, count)
	for number := range count {
		all = append(all, `{"op":"add","path":"/labels/k`+strconv.Itoa(number)+`","value":""}`)
	}

	return "[" + strings.Join(all, ",") + "]"
}

const addRoom = `[{"op":"add","path":"/labels/room","value":"study"}]`

// refusedPatches are bodies that a request with the worker's tag gets 400 for, each with
// what the answer says.
func refusedPatches() map[string]string {
	const own, lacks = "belong to the worker", "lacks a label"

	return map[string]string{
		operations(65): badRequest, `[]`: badRequest, `{}`: badRequest, `null`: badRequest,
		``: badRequest, operations(63): "64 labels", // The fixture has two labels.
		`[{"op":"add","path":"/labels/os","value":"plan9"}]`:          own,
		`[{"op":"remove","path":"/labels/hypervisor"}]`:               own,
		`[{"op":"replace","path":"/labels/architecture","value":""}]`: own,
		`[{"op":"remove","path":"/labels/room"}]`:                     lacks,
		`[{"op":"replace","path":"/labels/room","value":"x"}]`:        lacks,
		`[{"op":"add","path":"/labels/room","value":"a b"}]`:          own,
		`[{"op":"add","path":"/labels/room"}]`:                        badRequest,
		`[{"op":"add","path":"/labels/room","value":null}]`:           badRequest,
		`[{"op":"add","path":"/labels/room","value":1}]`:              badRequest,
		`[{"op":"remove","path":"/labels/network","value":""}]`:       badRequest,
		`[{"op":"remove","path":"/labels/network","value":null}]`:     badRequest,
		`[{"op":"move","path":"/labels/network"}]`:                    badRequest,
		`[{"op":"add","path":"/spec/unschedulable","value":"x"}]`:     badRequest,
		`[{"op":"add","path":"/labels/room","value":"x","from":""}]`:  badRequest,
	}
}

// Safety: each refusal has its status and code, and only a whole patch on the labels of
// people, with the worker's tag, changes anything.
func TestWorkerLabelBodies(t *testing.T) {
	t.Parallel()

	patch := func(body string, status int, tag, says string) {
		t.Helper()

		got, gotTag, answer := change(t, workerFixture{nil}, http.MethodPatch,
			fixtureRoute, body, fixtureTag)
		if got != status || gotTag != tag || !strings.Contains(answer, says) {
			t.Errorf("%.80s: %d %q %s", body, got, gotTag, answer)
		}
	}

	const next = `"` + fixtureWorker + `:2"`

	patch(addRoom, http.StatusOK, next, `"room":"study"`)
	patch(`[{"op":"remove","path":"/labels/network"}]`, http.StatusOK, next, `"architecture"`)
	patch(`[{"op":"replace","path":"/labels/network","value":""}]`,
		http.StatusOK, next, `"network":""`)
	// The fixture has two labels, so 62 more make 64.
	patch(operations(62), http.StatusOK, next, `"k61":""`)
	patch(strings.Repeat(" ", maxRequest+1),
		http.StatusRequestEntityTooLarge, "", "request-too-large")

	for body, says := range refusedPatches() {
		patch(body, http.StatusBadRequest, "", says)
	}
}

// Safety: a patch needs the tag of this worker at this revision, and a server that
// can answer.
func TestWorkerLabelTarget(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		target, code string
		status       int
		fails        error
		tags         []string
	}{
		{fixtureRoute + "?dry_run=true", badRequest, 400, nil, []string{fixtureTag}},
		{fixtureRoute, noTag, 428, nil, nil},
		{fixtureRoute, staleTag, 412, nil, []string{`"` + fixtureWorker + `:2"`}},
		{fixtureRoute, badRequest, 400, nil, []string{"W/" + fixtureTag}},
		{fixtureRoute, badRequest, 400, nil, []string{fixtureTag, fixtureTag}},
		{"/api/v1/workers/gone", noWorker, 404, nil, []string{fixtureTag}},
		{fixtureRoute, "internal-error", 500, io.ErrClosedPipe, []string{fixtureTag}},
	} {
		status, tag, body := change(t, workerFixture{test.fails}, http.MethodPatch,
			test.target, addRoom, test.tags...)
		if status != test.status || tag != "" || !strings.Contains(body, test.code) {
			t.Errorf("%s %q: %d %q %s", test.target, test.tags, status, tag, body)
		}
	}
}

// Safety: cordon and uncordon take no body, need the tag of this worker at this
// revision, and answer with the worker and its tag.
func TestWorkerCordonStatuses(t *testing.T) {
	t.Parallel()

	const (
		closed = `"spec":{"unschedulable":true}`
		open   = `"spec":{"unschedulable":false}`
		next   = `"` + fixtureWorker + `:2"`
		old    = next
	)

	for action, shows := range map[string][2]string{"cordon": {closed, next}, "uncordon": {open, fixtureTag}} {
		route := fixtureRoute + "/" + action

		for _, test := range []struct {
			target, body, says, tag string
			status                  int
			fails                   error
			match                   []string
		}{
			{route, "", shows[0], shows[1], 200, nil, []string{fixtureTag}},
			{route, "{}", badRequest, "", 400, nil, []string{fixtureTag}},
			{route, " ", badRequest, "", 400, nil, []string{fixtureTag}},
			{route + "?dry_run=true", "", badRequest, "", 400, nil, []string{fixtureTag}},
			{route, "", noTag, "", 428, nil, nil},
			{route, "", staleTag, "", 412, nil, []string{old}},
			{route, "", badRequest, "", 400, nil, []string{fixtureTag, fixtureTag}},
			{"/api/v1/workers/gone/" + action, "", noWorker, "", 404, nil, []string{fixtureTag}},
			{route, "", "internal-error", "", 500, io.ErrClosedPipe, []string{fixtureTag}},
		} {
			status, tag, body := change(t, workerFixture{test.fails}, http.MethodPost,
				test.target, test.body, test.match...)
			if status != test.status || tag != test.tag || !strings.Contains(body, test.says) {
				t.Errorf(
					"%s %q %q: %d %q %s",
					test.target,
					test.body,
					test.match,
					status,
					tag,
					body,
				)
			}
		}
	}
}

// The decoder takes nothing that the schema refuses, and no change to a label of the
// worker.
func FuzzLabelPatch(f *testing.F) {
	for _, seed := range []string{
		`[{"op":"add","path":"/labels/room","value":"study"}]`,
		`[{"op":"replace","path":"/labels/a.b_c-1","value":""}]`,
		`[{"op":"remove","path":"/labels/room"}]`,
		`[{"op":"remove","path":"/labels/room","value":null}]`,
		`[{"op":"add","path":"/labels/os","value":"plan9"}]`,
		`[{"op":"add","path":"/labels/a~1b","value":"x"}]`,
		`[{"Op":"add","path":"/labels/a","value":"x"}]`,
		`[{"op":"add","op":"remove","path":"/labels/a"}]`,
		operations(65), `[null]`, `{}`, ``,
	} {
		f.Add([]byte(seed))
	}

	checker, err := wirecheck.New(serverv1.Schemas)
	if err != nil {
		f.Fatal(err)
	}

	f.Fuzz(func(t *testing.T, raw []byte) {
		changes, err := parseLabelPatch(raw)
		if err != nil {
			if changes != nil {
				t.Errorf("%q: changes beside %v", raw, err)
			}

			return
		}

		checkTaken(t, checker, raw, changes)
	})
}

// checkTaken fails the test unless the schema allows what the decoder took.
func checkTaken(
	t *testing.T, checker *wirecheck.Checker, raw []byte, changes []worker.LabelChange,
) {
	t.Helper()

	var value any

	err := json.Unmarshal(raw, &value)
	if err == nil {
		err = checker.Validate("UpdateWorkerRequest", value)
	}

	if err != nil || len(changes) == 0 || len(changes) > maxLabelChanges {
		t.Errorf("%q: %d changes, against the schema: %v", raw, len(changes), err)
	}

	for _, one := range changes {
		if worker.OwnLabel(one.Key) || one.Check() != nil {
			t.Errorf("%q: took %q", raw, one)
		}
	}
}
