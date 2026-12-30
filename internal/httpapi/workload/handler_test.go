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
	"strconv"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/httpapi/workload"
	"go.tbhb.dev/afakt/internal/modules/workloads"
)

const (
	startID    = "workload_start_01kc000000e008000000000002"
	workerID   = "worker_01kc000000e008000000000004"
	madeUp     = "made-up-token-of-this-test"
	secretName = "name-of-the-secret"
)

var errLocked = errors.New("the database is locked")

type claims struct {
	asked       []workloads.Claim
	credentials []workloads.Credential
	err         error
}

func (c *claims) Credentials(
	_ context.Context, claim workloads.Claim,
) ([]workloads.Credential, error) {
	c.asked = append(c.asked, claim)

	return c.credentials, c.err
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

func target(start, worker, run, reservation string) string {
	return "/v1/starts/" + start + "/credentials?id=" + worker + "&run=" + run +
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
				Token: workloads.NewCredentialToken(madeUp),
			}},
			`{"credentials":[{"kind":"github-token","name":"forge","token":"` + madeUp + `"}]}`,
		},
		"other kind": {
			[]workloads.Credential{{
				Name: "other", Kind: "other-kind",
				Token: workloads.NewCredentialToken(madeUp),
			}},
			`{"credentials":[{"kind":"other-kind","name":"other","token":"` + madeUp + `"}]}`,
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			module := &claims{nil, row.credentials, nil}
			answer, log := ask(t.Context(), t, module, target(startID, workerID, "3", "2"))

			if answer.Code != http.StatusOK || answer.Header().Get("Cache-Control") != "no-store" ||
				strings.TrimSpace(answer.Body.String()) != row.body {
				t.Errorf("got %d, %q, %s", answer.Code, answer.Header(), answer.Body)
			}

			want := workloads.Claim{StartID: startID, WorkerID: workerID, Run: 3, Reservation: 2}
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

			module := &claims{nil, nil, row.err}
			answer, log := ask(t.Context(), t, module, target(startID, workerID, "1", "1"))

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

	module := &claims{nil, nil, workloads.ErrCredentialsUnavailable}
	answer, _ := ask(ctx, t, module, target(startID, workerID, "1", "1"))

	refused(t, answer, http.StatusServiceUnavailable, "Cancelled")
}

func TestInvalidRequests(t *testing.T) {
	t.Parallel()

	const pasted = "pasted-by-mistake"

	tooLarge := strconv.FormatInt(1<<53, 10)
	suffix := strings.TrimPrefix(startID, "workload_start_")

	for _, request := range []string{
		target(pasted, workerID, "1", "1"),
		target(suffix, workerID, "1", "1"),
		target(startID, pasted, "1", "1"),
		target(startID, strings.TrimPrefix(workerID, "worker_"), "1", "1"),
		target(startID, workerID, "0", "1"),
		target(startID, workerID, "1", "0"),
		target(startID, workerID, tooLarge, "1"),
		target(startID, workerID, "1", tooLarge),
		target(startID, workerID, pasted, "1"),
		"/v1/starts/" + startID + "/credentials?run=1&reservation=1",
	} {
		module := &claims{nil, nil, nil}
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
		{Claims: &claims{nil, nil, nil}, Log: nil},
	} {
		handler, err := workload.New(deps)
		if err == nil || handler != nil {
			t.Errorf("New(%+v) = %v, %v", deps, handler, err)
		}
	}
}
