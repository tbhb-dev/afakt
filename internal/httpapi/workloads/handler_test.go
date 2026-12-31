// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workloads_test

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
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

// createOnly is the module for a test that only creates.
type createOnly struct {
	workloadapi.Workloads

	asked chan<- workloads.JobDisks
}

func (c createOnly) CreateWorkload(
	_ context.Context, request workloads.CreateWorkloadRequest,
) (workloads.WorkloadRecord, error) {
	c.asked <- request.Spec.Resources.Disks

	var record workloads.WorkloadRecord

	record.ID, record.FirstInstanceID = cursor, "workload_instance_01kc000000e008000000000001"
	record.State = workloads.WorkloadWaiting
	record.Spec = `{"type":"job","resources":{"vcpus":1,"memory":"2GiB",` +
		`"disks":{"workspace":"64GiB","scratch":"16GiB"}},"containers":[]}`

	return record, nil
}

// The sizes of a request reach the module, and the answer shows the stored ones.
func TestCreateWorkloadDisks(t *testing.T) {
	t.Parallel()

	const image = `"containers":[{"name":"main","command":[],"image":"a@sha256:` +
		`0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"}]}`

	for resources, want := range map[string]workloads.JobDisks{
		`{"vcpus":1,"memory":"2GiB"}`:                               {Workspace: "", Scratch: ""},
		`{"vcpus":1,"memory":"2GiB","disks":{"workspace":"63GiB"}}`: {Workspace: "63GiB", Scratch: ""},
		`{"vcpus":1,"memory":"2GiB","disks":{"scratch":"9GiB"}}`:    {Workspace: "", Scratch: "9GiB"},
	} {
		asked := make(chan workloads.JobDisks, 1)

		handler, err := workloadapi.New(workloadapi.Deps{
			Log:       slog.New(slog.DiscardHandler),
			Workloads: createOnly{Workloads: nil, asked: asked},
		})
		if err != nil || handler == nil {
			t.Fatalf("make workload handler: %v", err)

			return
		}

		mux := http.NewServeMux()
		handler.RegisterHTTP(mux)

		request := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/v1/workloads",
			strings.NewReader(`{"type":"Job","resources":`+resources+`,`+image))
		request.Header.Set("Content-Type", "application/json")

		recorder := httptest.NewRecorder()
		mux.ServeHTTP(recorder, request)

		if recorder.Code != http.StatusCreated || !strings.Contains(recorder.Body.String(),
			`"disks":{"scratch":"16GiB","workspace":"64GiB"}`) {
			t.Fatalf("%s: status %d, body %q", resources, recorder.Code, recorder.Body.String())
		}

		if got := <-asked; got != want {
			t.Errorf("%s: the module got %+v, want %+v", resources, got, want)
		}
	}
}
