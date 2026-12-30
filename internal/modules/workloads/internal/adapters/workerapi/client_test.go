// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workerapi_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/workerapi"
	sdk "go.tbhb.dev/afakt/sdk/go"
	"go.tbhb.dev/afakt/sdk/go/worker"
)

const (
	reportPath = "/v1/worker-reports"
	startPath  = "/v1/starts/one"
	digest     = "sha256:0000000000000000000000000000000000000000000000000000000000000000"
	stamp      = "2026-12-30T12:00:00.123Z"
)

func TestReport(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		checkRoute(t, req, http.MethodPost, reportPath)
		posted := decode[worker.WorkerReport](t, req)
		if posted.Id != "worker" || posted.Run != 2 || posted.Sequence != 5 ||
			posted.Labels.Os != "macos" || posted.Capacity.Memory != "8GiB" ||
			posted.Allocatable.Cpus != 2 || posted.WorkloadOverhead.Memory != "512MiB" ||
			posted.Complete == nil || !*posted.Complete || posted.Control == nil || *posted.Control != 7 {
			t.Errorf("report = %+v", posted)
		}
		if posted.Starts == nil || len(*posted.Starts) != 1 ||
			(*posted.Starts)[0].Phase != worker.WorkerReportStartPhaseRunning {
			t.Errorf("starts = %+v", posted.Starts)
		}
		if len(posted.Conditions) != 1 || posted.Conditions[0].Status != worker.WorkerReportConditionStatusTrue {
			t.Errorf("conditions = %+v", posted.Conditions)
		}

		write(t, w, `{"reservations":[{"start":"two","reservation":8}],"stops":[{"start":"three",
			"reservation":3,"reason":"UserRequest","terminationGrace":"12s","unknown":true}],"control":11}`)
	}))
	defer server.Close()

	client, err := worker.New(sdk.Config{
		Address: server.URL, Socket: "", CheckPeer: nil, Timeout: time.Nanosecond, MaxAnswer: 0,
	})
	if err != nil {
		t.Fatal(err)
	}

	var report workloads.Report

	report.ID, report.Run, report.Sequence = "worker", 2, 5
	report.OS, report.Architecture, report.Hypervisor = "macos", "arm64", "vz"
	report.Capacity = workloads.WorkerResources{CPUs: 4, MemoryBytes: 8 << 30, Workloads: 1}
	report.Allocatable = workloads.WorkerResources{CPUs: 2, MemoryBytes: 7 << 30, Workloads: 1}
	report.OverheadMemoryBytes, report.Complete = 512<<20, true
	report.Control = new(int64(7))
	report.Starts = []workloads.StartReport{
		{ID: "one", Reservation: 7, Phase: workloads.PhaseRunning, StartedAt: time.Time{}, Progress: nil},
	}

	got, err := workerapi.New(client).Report(t.Context(), report)
	want := workloads.Answer{
		Replaced: false, Control: 11,
		Reserved: []workloads.Offer{{StartID: "two", Reservation: 8, Number: 0}},
		Stops: []workloads.Stop{{
			StartID: "three", Reservation: 3, Number: 0, Reason: "UserRequest", Grace: 12 * time.Second, Unknown: true,
		}},
	}

	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("report answer = %+v, %v", got, err)
	}
}

func TestReportDeadline(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		write(t, w, `{"reservations":[],"stops":[]}`)
	}))
	defer server.Close()

	caller := new(checkDeadline)
	caller.do = server.Client().Do

	wire, err := worker.NewClientWithResponses(server.URL, worker.WithHTTPClient(caller))
	if err != nil {
		t.Fatal(err)
	}

	client := workerapi.New(wire)
	report, err := client.Report(t.Context(), workloads.Report{})
	remaining := time.Until(caller.deadline)
	if err != nil || report.Replaced || len(report.Stops) != 0 || remaining <= 10*time.Second ||
		remaining > 20*time.Second {
		t.Fatalf("report deadline in %v, answer %#v, err %v", remaining, report, err)
	}

	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()

	_, err = client.Report(ctx, workloads.Report{})
	deadline, _ := ctx.Deadline()
	if err != nil || !caller.deadline.Equal(deadline) {
		t.Fatalf("earlier deadline: got %v, want %v, err %v", caller.deadline, deadline, err)
	}

	cancel()
	if _, err = client.Report(ctx, workloads.Report{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled report: %v", err)
	}
}

type checkDeadline struct {
	deadline time.Time
	do       func(*http.Request) (*http.Response, error)
}

func (d *checkDeadline) Do(req *http.Request) (*http.Response, error) {
	d.deadline, _ = req.Context().Deadline()

	return d.do(req)
}

func TestClaimAndPrepare(t *testing.T) {
	t.Parallel()

	client := serving(t, func(w http.ResponseWriter, req *http.Request) {
		switch req.URL.Path {
		case startPath + "/preparation":
			checkRoute(t, req, http.MethodGet, startPath+"/preparation")
			checkQuery(t, req, map[string]string{"id": "worker", "run": "2", "reservation": "5"})
			write(t, w, `{"workloadID":"workload","image":"alpine","imageDigest":"`+digest+`",
				"resources":{"vcpus":2,"memory":"2GiB"},"disks":[{"name":"Scratch","size":"4GiB"},
				{"name":"Workspace","size":"8GiB"}]}`)
		case startPath + "/claim":
			checkRoute(t, req, http.MethodPost, startPath+"/claim")
			if got := decode[worker.StartClaimRequest](t, req); got.Id != "worker" || got.Run != 2 ||
				got.Reservation != 5 {
				t.Errorf("claim = %+v", got)
			}
			write(t, w, `{"receipt":{"control":6,"run":1,"claimedAt":"`+stamp+`","deadline":"`+stamp+`",
				"expiresAt":"`+stamp+`","command":["printf","worker ready"],"llmProfile":"claude-code:primary",
				"stopped":true}}`)
		default:
			t.Errorf("unexpected request %s", req.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	})

	claim := testClaim()
	prepared, err := client.Preparation(t.Context(), claim)
	if err != nil || prepared.WorkloadID != "workload" || prepared.Image != "alpine" ||
		prepared.ImageDigest != digest || prepared.VCPUs != 2 || prepared.Memory != "2GiB" ||
		prepared.WorkspaceBytes != 8<<30 || prepared.ScratchBytes != 4<<30 {
		t.Fatalf("preparation = %+v, %v", prepared, err)
	}

	answer, err := client.Claim(t.Context(), claim)
	at, _ := time.Parse(time.RFC3339, stamp)
	want := workloads.Receipt{
		Control: 6, Run: 1, ClaimedAt: at, Deadline: at, ExpiresAt: at, Stopped: true,
		Command: []string{"printf", "worker ready"}, LLMProfile: "claude-code:primary",
	}
	if err != nil || answer.Ended != nil || !reflect.DeepEqual(answer.Receipt, want) {
		t.Fatalf("claim = %+v, %v", answer, err)
	}
}

func TestMessages(t *testing.T) {
	t.Parallel()

	client := serving(t, func(w http.ResponseWriter, req *http.Request) {
		switch req.URL.Path {
		case startPath + "/refusal":
			checkRoute(t, req, http.MethodPost, startPath+"/refusal")
			got := decode[worker.StartRefusal](t, req)
			if got.Id != "worker" || got.Reservation != 5 || got.Run != 2 ||
				got.Reason != "ImageNotFound" || got.Message == nil || *got.Message != "image missing" {
				t.Errorf("refusal = %+v", got)
			}
		case startPath + "/outcome":
			checkRoute(t, req, http.MethodPost, startPath+"/outcome")
			got := decode[worker.StartOutcomeReport](t, req)
			if got.Id != "worker" || got.Reservation != 5 || got.Run != 2 {
				t.Errorf("outcome = %+v", got)
			}
			checkLost(t, got.Result)
		case startPath + "/end":
			checkRoute(t, req, http.MethodPost, startPath+"/end")
			got := decode[worker.StartEndReport](t, req)
			if !got.CreationMarker || got.Id != "worker" || got.Reservation != 5 || got.Run != 2 {
				t.Errorf("end = %+v", got)
			}
			checkLost(t, got.Result)
		case startPath + "/output":
			checkRoute(t, req, http.MethodPost, startPath+"/output")
			checkQuery(t, req, map[string]string{
				"id": "worker", "run": "2", "reservation": "5", "stream": "Stderr", "offset": "9", "digest": digest,
			})
			data, err := io.ReadAll(req.Body)
			if err != nil || string(data) != "bytes" || req.Header.Get("Content-Type") != "application/octet-stream" {
				t.Errorf("output = %q, %v", data, err)
			}

			write(t, w, `{"nextOffset":14,"stop":true}`)

			return
		default:
			t.Errorf("unexpected request %s", req.URL.Path)
		}

		write(t, w, "{}")
	})

	ctx, claim := t.Context(), testClaim()
	at, _ := time.Parse(time.RFC3339, stamp)

	var result workloads.Result

	result.Reason, result.StartedAt, result.FinishedAt = workloads.LostReason, at, at
	result.Stdout = workloads.ResultStream{Size: 8, Missing: true}

	err := errors.Join(
		client.Refuse(ctx, workloads.Refusal{Claim: claim, Reason: "image-not-found", Message: "image missing"}),
		client.Outcome(ctx, workloads.OutcomeReport{Claim: claim, Result: result}),
		client.End(ctx, workloads.EndReport{Claim: claim, Result: result, CreationMarker: true}),
	)
	if err != nil {
		t.Fatal(err)
	}

	part := workloads.OutputPart{
		StartID: claim.StartID, WorkerID: claim.WorkerID, Run: claim.Run, Reservation: claim.Reservation,
		Offset: 9, Stream: workloads.Stderr, Size: 5, Digest: digest,
	}

	answer, err := client.AppendOutput(ctx, part, strings.NewReader("bytes"))
	if err != nil || answer.NextOffset != 14 || !answer.Stop {
		t.Fatalf("output answer = %+v, %v", answer, err)
	}
}

func TestReportAndClaimRefusals(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name, body string
		status     int
		report     bool
		want       error
		replaced   bool
	}{
		{"removed", `{"removed":true}`, http.StatusOK, true, workloads.ErrRemoved, false},
		{"name in use", `{"code":"NameInUse"}`, http.StatusConflict, true, workloads.ErrNameInUse, false},
		{"replaced", "{}", http.StatusOK, true, nil, true},
		{"end refused", `{"code":"EndNotAccepted"}`, http.StatusConflict, false,
			workloads.RefusalError{Answer: "EndNotAccepted"}, false},
		{"outage", `{"code":"DatabaseUnavailable"}`, http.StatusServiceUnavailable, false, nil, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			client := serving(t, func(w http.ResponseWriter, _ *http.Request) {
				media := "application/json"
				if test.status != http.StatusOK {
					media = "application/problem+json"
				}

				w.Header().Set("Content-Type", media)
				w.WriteHeader(test.status)
				_, _ = io.WriteString(w, test.body)
			})

			if test.report {
				got, err := client.Report(t.Context(), workloads.Report{})
				if !errors.Is(err, test.want) || got.Replaced != test.replaced {
					t.Fatalf("report = %+v, %v", got, err)
				}

				return
			}

			err := client.End(t.Context(), workloads.EndReport{
				Claim: testClaim(), Result: workloads.Result{}, CreationMarker: false,
			})
			if test.want == nil {
				if _, final := errors.AsType[workloads.RefusalError](err); err == nil || final {
					t.Fatalf("retryable end error = %v", err)
				}
			} else if !errors.Is(err, test.want) {
				t.Fatalf("end error = %v, want %v", err, test.want)
			}
		})
	}
}

func checkLost(t *testing.T, got worker.StartResult) {
	t.Helper()

	if got.ExitCode != nil || got.Reason == nil || *got.Reason != "Lost" ||
		got.StartedAt == nil || *got.StartedAt != stamp || got.FinishedAt == nil || *got.FinishedAt != stamp ||
		got.Stdout.Size != 8 || !got.Stdout.Missing {
		t.Errorf("result = %+v", got)
	}
}

func testClaim() workloads.Claim {
	return workloads.Claim{StartID: "one", WorkerID: "worker", Run: 2, Reservation: 5}
}

func serving(t *testing.T, handler http.HandlerFunc) workerapi.Client {
	t.Helper()

	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	wire, err := worker.NewClientWithResponses(server.URL, worker.WithHTTPClient(server.Client()))
	if err != nil {
		t.Fatal(err)
	}

	return workerapi.New(wire)
}

func checkRoute(t *testing.T, req *http.Request, method, path string) {
	t.Helper()

	if req.Method != method || req.URL.Path != path {
		t.Errorf("route = %s %s, want %s %s", req.Method, req.URL.Path, method, path)
	}
}

func checkQuery(t *testing.T, req *http.Request, want map[string]string) {
	t.Helper()

	query := req.URL.Query()
	for key, value := range want {
		if query.Get(key) != value {
			t.Errorf("query %s = %q, want %q", key, query.Get(key), value)
		}
	}
}

func decode[T any](t *testing.T, req *http.Request) T {
	t.Helper()

	var got T
	if err := json.NewDecoder(req.Body).Decode(&got); err != nil {
		t.Errorf("decode %s: %v", req.URL.Path, err)
	}

	return got
}

func write(t *testing.T, w http.ResponseWriter, body string) {
	t.Helper()

	w.Header().Set("Content-Type", "application/json")
	if _, err := fmt.Fprint(w, body); err != nil {
		t.Errorf("send response: %v", err)
	}
}
