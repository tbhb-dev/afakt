// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workload_test

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/httpapi/workload"
	"go.tbhb.dev/afakt/internal/modules/workloads"
	api "go.tbhb.dev/afakt/sdk/go/workload"
)

const (
	instanceID = "workload_instance_01kc000000e008000000000002"
	madeUp     = "made-up-token-of-this-test"
	secretName = "name-of-the-secret"
)

// Credentials is the records' answer about the credentials of the current instance.
func (s *standIn) Credentials(
	_ context.Context, workloadID string, number int64,
) ([]workloads.Credential, error) {
	s.asked = append(s.asked, fmt.Sprintf("%s %d", workloadID, number))

	return s.credentials, s.refusal
}

// get asks for the credentials of an instance, with a token unless without is true.
func get(t *testing.T, base, instance string, without bool) (int, http.Header, string) {
	t.Helper()

	request, err := http.NewRequestWithContext(t.Context(), http.MethodGet,
		base+"/v1/workload-instances/"+instance+"/credentials", nil)
	if err != nil || request == nil {
		t.Fatal(err)

		return 0, nil, ""
	}

	if !without {
		request.Header.Set("Authorization", "Bearer "+madeUp+".of.caller")
	}

	response, err := http.DefaultClient.Do(request)
	if err != nil || response == nil {
		t.Fatal(err)

		return 0, nil, ""
	}

	defer func() { _ = response.Body.Close() }()

	raw, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}

	return response.StatusCode, response.Header, string(raw)
}

func working() *standIn {
	stand := new(standIn)
	stand.now = time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	stand.vouched = stand.now

	return stand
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

			stand := working()
			stand.credentials = row.credentials
			log := new(lines)

			status, header, body := get(t, serve(t, stand, log), instanceID, false)

			if status != http.StatusOK || header.Get("Cache-Control") != noStore ||
				strings.TrimSpace(body) != row.body {
				t.Errorf("got %d, %q, %s", status, header, body)
			}

			if !slices.Equal(stand.asked, []string{"workload_x 1"}) ||
				strings.Contains(log.String(), madeUp) {
				t.Errorf("asked for %v, and logged %q", stand.asked, log)
			}
		})
	}
}

// Only the ID of the token's own instance gets credentials. Every other one gets the
// answer of an instance that doesn't exist.
func TestCredentialsOfTheOwnInstanceAlone(t *testing.T) {
	t.Parallel()

	stand := working()
	base := serve(t, stand, new(lines))

	for _, other := range []string{
		"workload_instance_01kc000000e008000000000003",
		strings.TrimPrefix(instanceID, "workload_instance_"),
		"pasted-by-mistake",
	} {
		status, _, body := get(t, base, other, false)
		if status != http.StatusNotFound || !strings.Contains(body, "no such instance") {
			t.Errorf("%s: got %d %s", other, status, body)
		}
	}

	status, _, body := get(t, base, instanceID, true)
	if status != http.StatusUnauthorized || !strings.Contains(body, "InvalidToken") {
		t.Errorf("without a token: %d %s", status, body)
	}

	if len(stand.asked) != 0 {
		t.Errorf("asked for %v", stand.asked)
	}
}

func TestCredentialRefusals(t *testing.T) {
	t.Parallel()

	// An error of a store of secrets can quote a name or a value.
	cause := fmt.Errorf("%w: %s has %s", workloads.ErrCredentialsUnavailable, secretName, madeUp)

	for code, row := range map[string]struct {
		err    error
		status int
	}{
		"CredentialsNotAccepted": {workloads.ErrClaimRefused, http.StatusConflict},
		"InstanceNotCurrent":     {workloads.ErrInstanceNotCurrent, http.StatusForbidden},
		"CredentialsUnavailable": {cause, http.StatusServiceUnavailable},
		noDatabase:               {errBroken, http.StatusServiceUnavailable},
	} {
		t.Run(code, func(t *testing.T) {
			t.Parallel()

			stand := working()
			stand.refusal = row.err
			log := new(lines)

			status, _, body := get(t, serve(t, stand, log), instanceID, false)

			if status != row.status || !strings.Contains(body, `"code":"`+code+`"`) {
				t.Errorf("got %d %s, want %d %s", status, body, row.status, code)
			}

			both := body + log.String()
			if strings.Contains(both, madeUp) || strings.Contains(both, secretName) {
				t.Errorf("the answer or the log tells of the secret: %s", both)
			}

			// Only a failure of the server has its cause in the log.
			if strings.Contains(log.String(), errBroken.Error()) != (code == noDatabase) {
				t.Errorf("logged %q", log)
			}
		})
	}
}

func TestNewNeedsItsDependencies(t *testing.T) {
	t.Parallel()

	stand := working()
	whole := &workload.API{
		Proofs: stand, Instances: stand, Authority: stand, VouchClock: time.Now,
	}

	for _, deps := range []workload.Deps{
		{Log: slog.Default(), API: nil},
		{Log: nil, API: whole},
	} {
		handler, err := workload.New(deps)
		if err == nil || handler != nil {
			t.Errorf("New(%+v) = %v, %v", deps, handler, err)
		}
	}
}

// The Go syntax of a credentials answer names its own type and never has a token.
func TestAnswerGoSyntax(t *testing.T) {
	t.Parallel()

	answer := workload.GetInstanceCredentials200JSONResponse{
		Body: api.Credentials{Credentials: api.CredentialList{
			{Kind: workloads.GitHubTokenKind, Name: secretName, Token: madeUp, Placeholder: nil},
		}},
		Headers: workload.GetInstanceCredentials200ResponseHeaders{CacheControl: noStore},
	}

	got := fmt.Sprintf("%#v", answer)
	if !strings.HasPrefix(got, fmt.Sprintf("%T{", answer)) || strings.Contains(got, madeUp) {
		t.Errorf("got %s", got)
	}
}
