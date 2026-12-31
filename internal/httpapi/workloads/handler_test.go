// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workloads_test

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	workloadapi "go.tbhb.dev/afakt/internal/httpapi/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads"
)

const invalidRequest = "InvalidRequest"

const cursor = "workload_01kc000000e008000000000001"

var errInternal = errors.New("store failure")

type workloadList func(context.Context, string, int) (workloads.WorkloadPage, error)

// listOnly is the module for a test that only lists.
type listOnly struct {
	workloadapi.Workloads

	list workloadList
}

func (l listOnly) ListWorkloads(
	ctx context.Context,
	after string,
	limit int,
) (workloads.WorkloadPage, error) {
	return l.list(ctx, after, limit)
}

func TestListWorkloads(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		query, after, want string
		limit, status      int
		storeError         error
	}{
		{query: "", after: "", want: cursor, limit: 30, status: http.StatusOK, storeError: nil},
		{
			query: "?limit=1&after=" + cursor, after: cursor, want: "nextAfter", limit: 1,
			status: http.StatusOK, storeError: nil,
		},
		{
			query: "?limit=0", after: "", want: invalidRequest, limit: 0,
			status: http.StatusBadRequest, storeError: workloads.ErrInvalidWorkloadPage,
		},
		{
			query: "?after=", after: "", want: invalidRequest, limit: 30,
			status: http.StatusBadRequest, storeError: nil,
		},
		{
			query: "?limit=abc", after: "", want: invalidRequest, limit: 0,
			status: http.StatusBadRequest, storeError: nil,
		},
		{
			query: "?limit=2", after: "", want: "InternalError", limit: 2,
			status: http.StatusInternalServerError, storeError: errInternal,
		},
	} {
		t.Run(test.query, func(t *testing.T) {
			t.Parallel()

			list := fakeList(t, test.after, test.limit, test.storeError)
			recorder := recordList(t, list, test.query)

			if recorder.Code != test.status ||
				!strings.Contains(recorder.Body.String(), test.want) {
				t.Errorf("status %d, body %q", recorder.Code, recorder.Body.String())
			}
		})
	}
}

func fakeList(t *testing.T, wantAfter string, wantLimit int, storeErr error) workloadList {
	t.Helper()

	return func(_ context.Context, after string, limit int) (workloads.WorkloadPage, error) {
		if limit != wantLimit || after != wantAfter {
			t.Errorf("list after %q with limit %d", after, limit)
		}

		summary := workloads.WorkloadSummary{
			ID:        cursor,
			Image:     "example.test/image",
			Phase:     workloads.PhaseActive,
			CreatedAt: time.Unix(1, 0).UTC(),
		}

		return workloads.WorkloadPage{
			Workloads: []workloads.WorkloadSummary{summary}, Total: 2, NextAfter: cursor,
		}, storeErr
	}
}

func recordList(t *testing.T, list workloadList, query string) *httptest.ResponseRecorder {
	t.Helper()

	handler, err := workloadapi.New(
		workloadapi.Deps{
			Log:       slog.New(slog.DiscardHandler),
			Workloads: listOnly{Workloads: nil, list: list},
		},
	)
	if err != nil || handler == nil {
		t.Fatalf("make workload handler: %v", err)

		return httptest.NewRecorder()
	}

	mux := http.NewServeMux()
	handler.RegisterHTTP(mux)

	request := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		"/api/v1/workloads"+query,
		nil,
	)
	recorder := httptest.NewRecorder()
	mux.ServeHTTP(recorder, request)

	return recorder
}

// steered notes what the handler asks of the module for a run that attends.
type steered struct {
	workloadapi.Workloads

	created []workloads.CreateWorkloadRequest
	stops   []string
	attends []string
}

const instanceID = "workload_instance_01kc000000e008000000000002"

func (s *steered) CreateWorkload(
	_ context.Context, request workloads.CreateWorkloadRequest,
) (workloads.WorkloadRecord, error) {
	s.created = append(s.created, request)

	return workloads.WorkloadRecord{}, errInternal
}

func (s *steered) GetInstance(context.Context, string, string) (workloads.Instance, error) {
	var instance workloads.Instance

	instance.ID, instance.WorkloadID, instance.Command = instanceID, cursor, "[]"

	return instance, nil
}

func (s *steered) Attend(instance string) { s.attends = append(s.attends, instance) }

func (s *steered) StopInstance(
	_ context.Context, _, _ string, signal workloads.Signal, grace time.Duration,
) error {
	s.stops = append(s.stops, string(signal)+" "+grace.String())

	return nil
}

// A create says whether its caller attends, each read of the instance says
// whether it comes from that caller, and a stop has its signal and grace.
func TestAttendAndSignal(t *testing.T) {
	t.Parallel()

	module := &steered{Workloads: nil, created: nil, stops: nil, attends: nil}

	handler, err := workloadapi.New(workloadapi.Deps{
		Log: slog.New(slog.DiscardHandler), Workloads: module,
	})
	if err != nil || handler == nil {
		t.Fatalf("make workload handler: %v", err)

		return
	}

	mux := http.NewServeMux()
	handler.RegisterHTTP(mux)

	call := func(method, path, body string) int {
		request := httptest.NewRequestWithContext(
			t.Context(),
			method,
			path,
			strings.NewReader(body),
		)
		if body != "" {
			request.Header.Set("Content-Type", "application/json")
		}

		recorder := httptest.NewRecorder()
		mux.ServeHTTP(recorder, request)

		return recorder.Code
	}

	spec := `{"type":"Job","resources":{"vcpus":1,"memory":"1GiB"},"containers":[{"name":"main",` +
		`"image":"example.test/tools@sha256:` + strings.Repeat("0", 64) + `","command":[]}]}`
	instance := "/api/v1/workloads/" + cursor + "/instances/" + instanceID

	call(http.MethodPost, "/api/v1/workloads", spec)
	call(http.MethodPost, "/api/v1/workloads?attend=true", spec)
	call(http.MethodGet, instance, "")
	call(http.MethodGet, instance+"?attend=true", "")
	call(http.MethodPost, instance+"/stop", "")
	call(http.MethodPost, instance+"/stop", `{"signal":"INT","terminationGrace":"0s"}`)
	refused := call(http.MethodPost, instance+"/stop", `{"signal":"KILL"}`)

	if len(module.created) != 2 || module.created[0].Attended || !module.created[1].Attended {
		t.Errorf("created %+v", module.created)
	}

	if !slices.Equal(module.attends, []string{instanceID}) {
		t.Errorf("attends %q", module.attends)
	}

	if !slices.Equal(module.stops, []string{"TERM 10s", "INT 0s"}) ||
		refused != http.StatusBadRequest {
		t.Errorf("stops %q, KILL gave %d", module.stops, refused)
	}
}
