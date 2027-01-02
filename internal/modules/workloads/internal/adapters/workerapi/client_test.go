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
	"net/url"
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
	trustDomain  = "prod.example.com"
	workerID     = "worker"
	instanceID   = "one"
	reportPath   = "/v1/worker-reports"
	instancePath = "/v1/workload-instances/one"
	digest       = "sha256:0000000000000000000000000000000000000000000000000000000000000000"
	stamp        = "2026-12-30T12:00:00.123Z"
)

func TestReport(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(
		http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
			checkRoute(t, req, http.MethodPost, reportPath)
			checkJSON(t, req, `{
			"version":"dev","run":2,"sequence":5,
			"labels":{"os":"macos","architecture":"arm64","hypervisor":"vz"},"isolationLevel":"Hyper-V group",
			"capacity":{"cpus":4,"memory":"8GiB","workloads":1},
			"allocatable":{"cpus":2,"memory":"7GiB","workloads":1},"workloadOverhead":{"memory":"512MiB"},
			"conditions":[{"type":"Ready","status":"True","reason":""}],
			"instances":[{"id":"one","reservation":7,"phase":"Running"}],"complete":true,"control":7
		}`)
			reply(
				t,
				writer,
				`{"reservations":[{"instance":"two","reservation":8}],"stops":[{"instance":"three",
			"reservation":3,"reason":"UserRequest","terminationGrace":"12s","unknown":true}],"control":11}`,
			)
		}),
	)
	defer server.Close()

	client, err := worker.New(sdk.Config{
		Address: server.URL, Socket: "", CheckPeer: nil, Timeout: time.Nanosecond, MaxAnswer: 0,
	})
	if err != nil {
		t.Fatal(err)
	}

	got, err := workerapi.New(client, "").Report(t.Context(), testReport())
	want := workloads.Answer{
		Replaced: false, Control: 11,
		Reserved: []workloads.Offer{{InstanceID: "two", Reservation: 8, Number: 0}},
		Stops: []workloads.Stop{
			{
				InstanceID:  "three",
				Reservation: 3,
				Number:      0,
				Reason:      "UserRequest",
				Grace:       12 * time.Second,
				Unknown:     true,
			},
		},
	}

	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("report answer = %+v, %v", got, err)
	}
}

func testReport() workloads.Report {
	return workloads.Report{
		ID: workerID, Name: "", Version: "dev", Run: 2, Sequence: 5,
		OS: "macos", Architecture: "arm64", Hypervisor: "vz", IsolationLevel: workloads.HyperVGroup,
		Capacity:            workloads.WorkerResources{CPUs: 4, MemoryBytes: 8 << 30, Workloads: 1},
		Allocatable:         workloads.WorkerResources{CPUs: 2, MemoryBytes: 7 << 30, Workloads: 1},
		OverheadMemoryBytes: 512 << 20, Complete: true, Control: new(int64(7)), NotReadyReason: "",
		Instances: []workloads.InstanceReport{
			{
				ID:          "one",
				Reservation: 7,
				Phase:       workloads.PhaseRunning,
				StartedAt:   time.Time{},
				Progress:    nil,
			},
		},
	}
}

func TestReportDeadline(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(
		http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
			reply(t, writer, `{"reservations":[],"stops":[]}`)
		}),
	)
	defer server.Close()

	caller := new(checkDeadline)
	caller.do = server.Client().Do

	wire, err := worker.NewClientWithResponses(server.URL, worker.WithHTTPClient(caller))
	if err != nil {
		t.Fatal(err)
	}

	client := workerapi.New(wire, "")
	report, err := client.Report(t.Context(), testReport())
	remaining := time.Until(caller.deadline)

	if err != nil || report.Replaced || len(report.Stops) != 0 || remaining <= 10*time.Second ||
		remaining > 20*time.Second {
		t.Fatalf("report deadline in %v, answer %#v, err %v", remaining, report, err)
	}

	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()

	deadline, _ := ctx.Deadline()

	_, err = client.Report(ctx, testReport())
	if err != nil || !caller.deadline.Equal(deadline) {
		t.Fatalf("earlier deadline: got %v, want %v, err %v", caller.deadline, deadline, err)
	}

	cancel()

	_, err = client.Report(ctx, testReport())
	if !errors.Is(err, context.Canceled) {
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

func TestPreparation(t *testing.T) {
	t.Parallel()

	client := serving(t, func(writer http.ResponseWriter, req *http.Request) {
		checkRoute(t, req, http.MethodGet, instancePath+"/preparation")
		checkQuery(t, req, map[string]string{"run": "2", "reservation": "5"})
		reply(t, writer, `{"workloadID":"workload","image":"alpine","imageDigest":"`+digest+`",
			"resources":{"vcpus":2,"memory":"2GiB"},"disks":[{"name":"Scratch","size":"4GiB"},
			{"name":"Workspace","size":"8GiB"}]}`)
	})
	want := workloads.Preparation{
		WorkloadID: "workload", Image: "alpine", ImageDigest: digest,
		VCPUs: 2, Memory: "2GiB", WorkspaceBytes: 8 << 30, ScratchBytes: 4 << 30,
	}

	prepared, err := client.Preparation(t.Context(), testClaim())
	if err != nil || prepared != want {
		t.Fatalf("preparation = %+v, %v", prepared, err)
	}
}

func TestClaim(t *testing.T) {
	t.Parallel()

	client := serving(t, func(writer http.ResponseWriter, req *http.Request) {
		checkRoute(t, req, http.MethodPost, instancePath+"/claim")
		checkJSON(t, req, `{"run":2,"reservation":5}`)
		reply(
			t,
			writer,
			`{"receipt":{"control":6,"run":1,"claimedAt":"`+stamp+`","deadline":"`+stamp+`",
			"expiresAt":"`+stamp+`","command":["printf","worker ready"],"llmProfile":"claude-code:primary","stdin":true,
			"workspace":{"git":{"repository":"https://example.test/widgets.git","ref":"v1",
			"branch":"agent/fix","createBranch":true}},"stopped":true}}`,
		)
	})

	at, _ := time.Parse(time.RFC3339, stamp)
	want := workloads.ClaimAnswer{
		Receipt: workloads.Receipt{
			Control: 6, Run: 1, ClaimedAt: at, Deadline: at, ExpiresAt: at, Stopped: true,
			Command: []string{"printf", "worker ready"}, LLMProfile: "claude-code:primary",
			Workspace: &workloads.JobWorkspace{Git: &workloads.JobGit{
				Repository: "https://example.test/widgets.git", Ref: "v1", Branch: "agent/fix",
				CreateBranch: true,
			}},
			Stdin:        true,
			StdinContent: nil,
		},
		Ended: nil,
	}

	answer, err := client.Claim(t.Context(), testClaim())
	if err != nil || !reflect.DeepEqual(answer, want) {
		t.Fatalf("claim = %+v, %v", answer, err)
	}
}

func TestClaimRefusesBothKindsOfInput(t *testing.T) {
	t.Parallel()

	client := serving(t, func(writer http.ResponseWriter, _ *http.Request) {
		reply(t, writer, `{"receipt":{"control":6,"run":1,"claimedAt":"`+stamp+`",
			"command":[],"stopped":false,"stdin":true,"stdinContent":{"id":"input",
			"size":0,"digest":"`+digest+`"}}}`)
	})

	_, err := client.Claim(t.Context(), testClaim())
	if err == nil || !strings.Contains(err.Error(), "both live and stored input") {
		t.Errorf("claim with both kinds of input: %v", err)
	}
}

func TestMessages(t *testing.T) {
	t.Parallel()

	lost := `{"reason":"Lost","startedAt":"` + stamp + `","finishedAt":"` + stamp + `",
		"stdout":{"size":8,"missing":true},"stderr":{"size":0,"missing":false}}`
	payloads := map[string]string{
		instancePath + "/refusal": `{"run":2,"reservation":5,"reason":"ImageNotFound",` +
			`"message":"image missing"}`,
		instancePath + "/outcome": `{"run":2,"reservation":5,"result":` + lost + `}`,
		instancePath + "/end":     `{"run":2,"reservation":5,"creationMarker":true,"result":` + lost + `}`,
	}
	client := serving(t, func(writer http.ResponseWriter, req *http.Request) {
		checkRoute(t, req, http.MethodPost, req.URL.Path)
		checkJSON(t, req, payloads[req.URL.Path])
		reply(t, writer, "{}")
	})

	ctx, claim := t.Context(), testClaim()
	at, _ := time.Parse(time.RFC3339, stamp)

	var result workloads.Result

	result.Reason, result.StartedAt, result.FinishedAt = workloads.LostReason, at, at
	result.Stdout = workloads.ResultStream{Size: 8, Missing: true}

	err := errors.Join(
		client.Refuse(
			ctx,
			workloads.Refusal{Claim: claim, Reason: "image-not-found", Message: "image missing"},
		),
		client.Outcome(ctx, workloads.OutcomeReport{Claim: claim, Result: result}),
		client.End(ctx, workloads.EndReport{Claim: claim, Result: result, CreationMarker: true}),
	)
	if err != nil {
		t.Fatal(err)
	}
}

func TestOutput(t *testing.T) {
	t.Parallel()

	client := serving(t, func(writer http.ResponseWriter, req *http.Request) {
		checkRoute(t, req, http.MethodPost, instancePath+"/output")
		checkQuery(t, req, map[string]string{
			"run":         "2",
			"reservation": "5",
			"stream":      "Stderr",
			"offset":      "9",
			"digest":      digest,
		})

		data, err := io.ReadAll(req.Body)
		if err != nil || string(data) != "bytes" ||
			req.Header.Get("Content-Type") != "application/octet-stream" {
			t.Errorf("output = %q, %v", data, err)
		}

		reply(t, writer, `{"nextOffset":14,"stop":true}`)
	})
	part := workloads.OutputPart{
		InstanceID: instanceID, WorkerID: workerID, Run: 2, Reservation: 5,
		Offset: 9, Stream: workloads.Stderr, Size: 5, Digest: digest,
	}

	answer, err := client.AppendOutput(t.Context(), part, strings.NewReader("bytes"))
	if err != nil || answer.NextOffset != 14 || !answer.Stop {
		t.Fatalf("output answer = %+v, %v", answer, err)
	}
}

func TestEndNamesPatchFailure(t *testing.T) {
	t.Parallel()

	client := serving(t, func(writer http.ResponseWriter, req *http.Request) {
		data, err := io.ReadAll(req.Body)
		if err != nil || !strings.Contains(string(data), `"patchFailure":"PatchTooLarge"`) {
			t.Errorf("end = %s, %v", data, err)
		}

		reply(t, writer, `{}`)
	})

	var end workloads.EndReport

	end.Claim, end.PatchFailure = testClaim(), workloads.PatchTooLarge

	err := client.End(t.Context(), end)
	if err != nil {
		t.Fatal(err)
	}
}

func TestStorePatch(t *testing.T) {
	t.Parallel()

	client := serving(t, func(writer http.ResponseWriter, req *http.Request) {
		checkRoute(t, req, http.MethodPut, instancePath+"/patch")

		want := "digest=" + url.QueryEscape(digest) + "&reservation=5&run=2"
		if got := req.URL.Query().Encode(); got != want {
			t.Errorf("query = %q, want %q", got, want)
		}

		data, err := io.ReadAll(req.Body)
		if err != nil || string(data) != "bytes" {
			t.Errorf("patch = %q, %v", data, err)
		}

		reply(t, writer, `{}`)
	})
	upload := workloads.PatchUpload{Claim: testClaim(), Digest: digest}

	err := client.StorePatch(t.Context(), upload, strings.NewReader("bytes"))
	if err != nil {
		t.Fatal(err)
	}

	for code, want := range map[string]struct {
		status int
		err    error
	}{
		"PatchNotAccepted": {http.StatusConflict, workloads.ErrPatchRefused},
		"PatchConflict":    {http.StatusConflict, workloads.ErrPatchConflict},
		"ContentStoreFull": {http.StatusInsufficientStorage, workloads.ErrContentStoreFull},
	} {
		client = withReply(t, want.status, `{"code":"`+code+`"}`)

		err = client.StorePatch(t.Context(), upload, strings.NewReader("bytes"))
		if !errors.Is(err, want.err) {
			t.Errorf("%s: %v", code, err)
		}
	}
}

func TestReportRefusals(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name, body   string
		status       int
		want         error
		wantReplaced bool
	}{
		{"removed", `{"code":"WorkerRemoved"}`, http.StatusForbidden, workloads.ErrRemoved, false},
		{
			"superseded", `{"code":"RunSuperseded"}`, http.StatusConflict,
			workloads.ErrRunSuperseded, false,
		},
		{"replaced", "{}", http.StatusOK, nil, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			client := withReply(t, test.status, test.body)

			got, err := client.Report(t.Context(), testReport())
			if !errors.Is(err, test.want) || got.Replaced != test.wantReplaced {
				t.Fatalf("report = %+v, %v", got, err)
			}
		})
	}
}

func TestFinalRefusal(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name, body string
		status     int
		final      bool
	}{
		{"end refused", `{"code":"EndNotAccepted"}`, http.StatusConflict, true},
		{"outage", `{"code":"DatabaseUnavailable"}`, http.StatusServiceUnavailable, false},
		{"wrong status", `{"code":"EndNotAccepted"}`, http.StatusServiceUnavailable, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			client := withReply(t, test.status, test.body)

			var result workloads.Result

			err := client.End(t.Context(), workloads.EndReport{
				Claim: testClaim(), Result: result, CreationMarker: false,
			})
			_, final := errors.AsType[workloads.RefusalError](err)

			if err == nil || final != test.final {
				t.Fatalf("end error = %v, want final %t", err, test.final)
			}
		})
	}
}

func testClaim() workloads.Claim {
	return workloads.Claim{InstanceID: instanceID, WorkerID: workerID, Run: 2, Reservation: 5}
}

func withReply(t *testing.T, status int, body string) workerapi.Client {
	t.Helper()

	return serving(t, func(writer http.ResponseWriter, _ *http.Request) {
		if status == http.StatusOK {
			reply(t, writer, body)

			return
		}

		writer.Header().Set("Content-Type", "application/problem+json")
		writer.WriteHeader(status)

		_, err := io.WriteString(writer, body)
		if err != nil {
			t.Errorf("send problem: %v", err)
		}
	})
}

func serving(t *testing.T, handler http.HandlerFunc) workerapi.Client {
	t.Helper()

	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	wire, err := worker.NewClientWithResponses(server.URL, worker.WithHTTPClient(server.Client()))
	if err != nil {
		t.Fatal(err)
	}

	return workerapi.New(wire, trustDomain)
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

func checkJSON(t *testing.T, req *http.Request, expected string) {
	t.Helper()

	var got, want any

	err := errors.Join(
		json.NewDecoder(req.Body).Decode(&got),
		json.Unmarshal([]byte(expected), &want),
	)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("%s body = %+v, want %s, err %v", req.URL.Path, got, expected, err)
	}
}

func reply(t *testing.T, writer http.ResponseWriter, body string) {
	t.Helper()

	writer.Header().Set("Content-Type", "application/json")

	_, err := io.WriteString(writer, body)
	if err != nil {
		t.Errorf("send response: %v", err)
	}
}

func TestReissue(t *testing.T) {
	t.Parallel()

	const (
		origin = "https://workload-api.example.com:8444"
		given  = "made-up-token-of-the-supervisor"
	)

	client := serving(t, func(writer http.ResponseWriter, req *http.Request) {
		checkRoute(t, req, http.MethodPost, instancePath+"/reissue")
		checkJSON(t, req, `{"run":2}`)
		writer.Header().Set("Cache-Control", "no-store")
		reply(t, writer, `{"token":"`+given+`","expiresInSeconds":900,"trustBundle":{"keys":[]},`+
			`"workloadAPIOrigin":"`+origin+`"}`)
	})

	got, err := client.Reissue(t.Context(), testClaim())
	if err != nil || got.Token.Reveal() != given || got.TrustDomain != trustDomain ||
		string(got.TrustBundle) != `{"keys":[]}` || got.Origin != origin {
		t.Fatalf("reissue = %v, %v", got, err)
	}

	if strings.Contains(fmt.Sprintf("%v %+v %#v", got, got, got), given) {
		t.Error("the token is printed")
	}
}

// The answers that forbid a boot are told apart from a server that's away.
func TestReissueRefusals(t *testing.T) {
	t.Parallel()

	for name, row := range map[string]struct {
		status int
		body   string
		want   error
	}{
		"ended": {http.StatusForbidden, `{"code":"InstanceEnded"}`, workloads.ErrInstanceEnded},
		"superseded": {
			http.StatusConflict, `{"code":"RunSuperseded"}`, workloads.ErrRunSuperseded,
		},
		"removed": {http.StatusForbidden, `{"code":"WorkerRemoved"}`, workloads.ErrRemoved},
		"unknown": {
			http.StatusNotFound, `{"code":"NotFound"}`, workloads.RefusalError{Answer: "NotFound"},
		},
		"away": {http.StatusServiceUnavailable, `{"code":"SigningFailed"}`, nil},
	} {
		client := withReply(t, row.status, row.body)

		got, err := client.Reissue(t.Context(), testClaim())
		_, refused := errors.AsType[workloads.RefusalError](err)

		if err == nil || got.Token.Reveal() != "" || row.want != nil && !errors.Is(err, row.want) ||
			row.want == nil && (refused || errors.Is(err, workloads.ErrInstanceEnded) ||
				errors.Is(err, workloads.ErrRunSuperseded)) {
			t.Errorf("%s: got %v", name, err)
		}
	}
}
