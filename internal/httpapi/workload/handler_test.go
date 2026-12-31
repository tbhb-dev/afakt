// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workload_test

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/httpapi/workload"
	"go.tbhb.dev/afakt/internal/modules/workloads"
	api "go.tbhb.dev/afakt/sdk/go/workload"
)

const (
	instanceID = "workload_instance_01kc000000e008000000000002"
	workerID   = "worker_01kc000000e008000000000004"
	madeUp     = "made-up-token-of-this-test"
	secretName = "name-of-the-secret"
)

var errLocked = errors.New("the database is locked")

type claims struct {
	asked       []workloads.Claim
	recorded    []workloads.WorkspaceStatus
	credentials []workloads.Credential
	err         error
}

func (c *claims) Credentials(
	_ context.Context, claim workloads.Claim,
) ([]workloads.Credential, error) {
	c.asked = append(c.asked, claim)

	return c.credentials, c.err
}

func (c *claims) RecordWorkspace(
	_ context.Context, claim workloads.Claim, status workloads.WorkspaceStatus,
) error {
	c.asked = append(c.asked, claim)
	c.recorded = append(c.recorded, status)

	return c.err
}

// ask sends one request to the handler, and returns its answer and its log.
func ask(
	ctx context.Context, t *testing.T, module *claims, target string,
) (*httptest.ResponseRecorder, string) {
	t.Helper()

	var log bytes.Buffer

	handler, err := workload.New(workload.Deps{
		Claims: module, Log: slog.New(slog.NewTextHandler(&log, nil)),
	})
	if err != nil || handler == nil {
		t.Fatal(err)

		return httptest.NewRecorder(), "" // For the nil analyzer.
	}

	mux := http.NewServeMux()
	handler.RegisterHTTP(mux)

	answer := httptest.NewRecorder()
	mux.ServeHTTP(answer, httptest.NewRequestWithContext(ctx, http.MethodGet, target, nil))

	return answer, log.String()
}

func target(instance, worker, run, reservation string) string {
	return "/v1/workload-instances/" + instance + "/credentials?id=" + worker + "&run=" + run +
		"&reservation=" + reservation
}

func TestCredentials(t *testing.T) {
	t.Parallel()

	for name, row := range map[string]struct {
		credentials []workloads.Credential
		body        string
	}{
		"none": {nil, `{"credentials":[]}`},
		"one": {
			[]workloads.Credential{{
				Name: "forge", Kind: workloads.GitHubTokenKind,
				Token:       workloads.NewCredentialToken(madeUp),
				Placeholder: nil,
			}},
			`{"credentials":[{"kind":"github-token","name":"forge","token":"` + madeUp + `"}]}`,
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			module := &claims{nil, nil, row.credentials, nil}
			answer, log := ask(t.Context(), t, module, target(instanceID, workerID, "3", "2"))

			if answer.Code != http.StatusOK || answer.Header().Get("Cache-Control") != "no-store" ||
				strings.TrimSpace(answer.Body.String()) != row.body {
				t.Errorf("got %d, %q, %s", answer.Code, answer.Header(), answer.Body)
			}

			want := workloads.Claim{
				InstanceID:  instanceID,
				WorkerID:    workerID,
				Run:         3,
				Reservation: 2,
			}
			if len(module.asked) != 1 || module.asked[0] != want || log != "" {
				t.Errorf("asked for %+v, and logged %q", module.asked, log)
			}
		})
	}
}

func refused(t *testing.T, answer *httptest.ResponseRecorder, status int, code string) {
	t.Helper()

	var problem struct {
		Code, TraceID, Detail string
		Status                int
	}

	err := json.Unmarshal(answer.Body.Bytes(), &problem, json.MatchCaseInsensitiveNames(true))
	if err != nil || answer.Code != status || problem.Status != status || problem.Code != code ||
		problem.TraceID == "" || problem.Detail == "" ||
		answer.Header().Get("Content-Type") != "application/problem+json" {
		t.Errorf("got %d %s, want %d %s: %v", answer.Code, answer.Body, status, code, err)
	}
}

func TestRefusals(t *testing.T) {
	t.Parallel()

	// An error of a store of secrets can quote a name or a value.
	cause := fmt.Errorf("%w: %s has %s", workloads.ErrCredentialsUnavailable, secretName, madeUp)

	for code, row := range map[string]struct {
		err    error
		status int
		logged bool
	}{
		"CredentialsNotAccepted": {workloads.ErrClaimRefused, http.StatusConflict, false},
		"NotFound":               {workloads.ErrWorkloadNotFound, http.StatusNotFound, false},
		"CredentialsUnavailable": {cause, http.StatusServiceUnavailable, false},
		"DatabaseUnavailable":    {errLocked, http.StatusServiceUnavailable, true},
	} {
		t.Run(code, func(t *testing.T) {
			t.Parallel()

			module := &claims{nil, nil, nil, row.err}
			answer, log := ask(t.Context(), t, module, target(instanceID, workerID, "1", "1"))

			refused(t, answer, row.status, code)

			both := answer.Body.String() + log
			if strings.Contains(both, madeUp) || strings.Contains(both, secretName) {
				t.Errorf("the answer or the log tells of the secret: %s", both)
			}

			if !strings.Contains(log, "code="+code) ||
				strings.Contains(log, row.err.Error()) != row.logged {
				t.Errorf("logged %q", log)
			}
		})
	}
}

func TestCancelled(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	module := &claims{nil, nil, nil, workloads.ErrCredentialsUnavailable}
	answer, _ := ask(ctx, t, module, target(instanceID, workerID, "1", "1"))

	refused(t, answer, http.StatusServiceUnavailable, "Cancelled")
}

func TestInvalidRequests(t *testing.T) {
	t.Parallel()

	const pasted = "pasted-by-mistake"

	tooLarge := strconv.FormatInt(1<<53, 10)
	suffix := strings.TrimPrefix(instanceID, "workload_instance_")

	for _, request := range []string{
		target(pasted, workerID, "1", "1"),
		target(suffix, workerID, "1", "1"),
		target(instanceID, pasted, "1", "1"),
		target(instanceID, strings.TrimPrefix(workerID, "worker_"), "1", "1"),
		target(instanceID, workerID, "0", "1"),
		target(instanceID, workerID, "1", "0"),
		target(instanceID, workerID, tooLarge, "1"),
		target(instanceID, workerID, "1", tooLarge),
		target(instanceID, workerID, pasted, "1"),
		"/v1/workload-instances/" + instanceID + "/credentials?run=1&reservation=1",
	} {
		module := &claims{nil, nil, nil, nil}
		answer, log := ask(t.Context(), t, module, request)

		refused(t, answer, http.StatusBadRequest, "InvalidRequest")

		if len(module.asked) != 0 || strings.Contains(answer.Body.String()+log, pasted) {
			t.Errorf("%s: asked %+v, answered %s, logged %q",
				request, module.asked, answer.Body, log)
		}
	}
}

func TestNewNeedsItsDependencies(t *testing.T) {
	t.Parallel()

	for _, deps := range []workload.Deps{
		{Claims: nil, Log: slog.Default()},
		{Claims: &claims{nil, nil, nil, nil}, Log: nil},
	} {
		handler, err := workload.New(deps)
		if err == nil || handler != nil {
			t.Errorf("New(%+v) = %v, %v", deps, handler, err)
		}
	}
}

// The handler keeps what a supervisor says about a workspace, and refuses what
// the server couldn't store, without repeating it.
func TestRecordInstanceWorkspace(t *testing.T) {
	t.Parallel()

	commit := strings.Repeat("a", 40)
	body := func(commit, branch string) string {
		return `{"id":"` + workerID + `","run":1,"reservation":1,"commit":"` + commit + `"` +
			branch + `}`
	}

	for name, row := range map[string]struct {
		body     string
		err      error
		status   int
		recorded []workloads.WorkspaceStatus
	}{
		"a branch": {
			body(commit, `,"branch":"main"`), nil, http.StatusNoContent,
			[]workloads.WorkspaceStatus{{Commit: commit, Branch: "main"}},
		},
		"a detached HEAD": {
			body(commit, ""), nil, http.StatusNoContent,
			[]workloads.WorkspaceStatus{{Commit: commit, Branch: ""}},
		},
		"no commit":     {body("main", ""), nil, http.StatusBadRequest, nil},
		"an empty name": {body(commit, `,"branch":""`), nil, http.StatusBadRequest, nil},
		"not JSON":      {"{", nil, http.StatusBadRequest, nil},
		"not its claim": {
			body(commit, ""), workloads.ErrClaimRefused, http.StatusConflict,
			[]workloads.WorkspaceStatus{{Commit: commit, Branch: ""}},
		},
		"the database fails": {
			body(commit, ""), errLocked, http.StatusServiceUnavailable,
			[]workloads.WorkspaceStatus{{Commit: commit, Branch: ""}},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			module := &claims{nil, nil, nil, row.err}

			handler, err := workload.New(workload.Deps{
				Claims: module, Log: slog.New(slog.DiscardHandler),
			})
			if err != nil {
				t.Fatal(err)
			}

			mux := http.NewServeMux()
			handler.RegisterHTTP(mux)

			answer := httptest.NewRecorder()
			request := httptest.NewRequestWithContext(t.Context(), http.MethodPost,
				"/v1/workload-instances/"+instanceID+"/workspace", strings.NewReader(row.body))
			request.Header.Set("Content-Type", "application/json")
			mux.ServeHTTP(answer, request)

			if answer.Code != row.status || !slices.Equal(module.recorded, row.recorded) {
				t.Errorf("status %d, recorded %v", answer.Code, module.recorded)
			}
		})
	}
}

// The Go syntax of a credentials answer names its own type and never has a token.
func TestAnswerGoSyntax(t *testing.T) {
	t.Parallel()

	answer := workload.GetInstanceCredentials200JSONResponse{
		Body: api.Credentials{Credentials: api.CredentialList{
			{Kind: workloads.GitHubTokenKind, Name: secretName, Token: madeUp, Placeholder: nil},
		}},
		Headers: workload.GetInstanceCredentials200ResponseHeaders{CacheControl: "no-store"},
	}

	got := fmt.Sprintf("%#v", answer)
	if !strings.HasPrefix(got, fmt.Sprintf("%T{", answer)) || strings.Contains(got, madeUp) {
		t.Errorf("got %s", got)
	}
}
