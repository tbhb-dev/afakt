// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/app"
)

const credentialSpec = `{"credentials":[{"name":"forge","githubPersonalAccessToken":{"secretName":"saved-token"}}]}`

type credentialRecords struct{ *memory }

func (r credentialRecords) ReadCredentials(
	_ context.Context,
	claim workloads.Claim,
) (app.CredentialRow, error) {
	instance, found := r.instances[claim.InstanceID]
	if !found {
		return app.CredentialRow{}, workloads.ErrWorkloadNotFound
	}

	return app.CredentialRow{
		Instance: instance,
		Worker:   r.worker(claim.WorkerID),
		Spec:     r.workloads[instance.WorkloadID].Spec,
	}, nil
}

type tokenReader func(context.Context, string, string) (workloads.CredentialToken, error)

func (reader tokenReader) GitHubToken(
	ctx context.Context, project, name string,
) (workloads.CredentialToken, error) {
	return reader(ctx, project, name)
}

func TestInstanceCredentials(t *testing.T) {
	t.Parallel()

	var reads int

	ctx, store := t.Context(), oneInstance()
	setCredentialSpec(store, credentialSpec)

	gotToken := workloads.NewCredentialToken("fixture token")

	service := credentialClaims(
		store,
		func(_ context.Context, project, name string) (workloads.CredentialToken, error) {
			reads++

			if project != projectID || name != "saved-token" {
				t.Fatalf("looked up %q in %q", name, project)
			}

			return gotToken, nil
		},
	)

	expectCredentialRefusal(t, service, holder())

	_, err := service.Claim(ctx, holder())
	if err != nil {
		t.Fatal(err)
	}

	expectForgeCredential(t, service, gotToken)

	for _, claim := range []workloads.Claim{
		{InstanceID: "s", WorkerID: "x", Run: 2, Reservation: 1},
		{InstanceID: "s", WorkerID: "w", Run: 2, Reservation: 2},
		{InstanceID: "s", WorkerID: "w", Run: 1, Reservation: 1},
	} {
		expectCredentialRefusal(t, service, claim)
	}

	// The run that started again gets them, and the run before it no longer does.
	restarted := holder()
	restarted.Run++
	row := store.rows["w"]
	row.Run = restarted.Run
	store.rows["w"] = row

	expectCredentialRefusal(t, service, holder())

	credentials, err := service.Credentials(ctx, restarted)
	if err != nil || len(credentials) != 1 {
		t.Fatalf("after a restart: %v, %v", credentials, err)
	}

	if reads != 2 {
		t.Fatalf("the secrets port was called %d times", reads)
	}
}

func expectForgeCredential(t *testing.T, service app.Claims, token workloads.CredentialToken) {
	t.Helper()

	credentials, err := service.Credentials(t.Context(), holder())
	if err != nil || len(credentials) != 1 || credentials[0].Name != "forge" ||
		credentials[0].Kind != workloads.GitHubTokenKind || credentials[0].Token.Reveal() != token.Reveal() {
		t.Fatalf("got %v, %v", credentials, err)
	}
}

var errTokenProvider = errors.New("provider error includes a private token")

func TestCredentialErrors(t *testing.T) {
	t.Parallel()

	store := oneInstance()
	claim := holder()
	ctx := t.Context()

	_, err := claims(store).Claim(ctx, claim)
	if err != nil {
		t.Fatal(err)
	}

	service := credentialClaims(store, nil)

	list, err := service.Credentials(ctx, claim)
	if err != nil || list == nil || len(list) != 0 {
		t.Fatalf("empty spec: got %#v, %v", list, err)
	}

	missing := claim
	missing.InstanceID = "no-such-instance"

	_, err = service.Credentials(ctx, missing)
	if !errors.Is(err, workloads.ErrWorkloadNotFound) {
		t.Errorf("missing instance: %v", err)
	}

	for _, spec := range []workloads.StoredSpec{`{"credentials":"wrong shape"}`, credentialSpec} {
		setCredentialSpec(store, spec)

		_, err = service.Credentials(ctx, claim)
		if !errors.Is(err, workloads.ErrCredentialsUnavailable) {
			t.Errorf("unavailable references: %v", err)
		}
	}

	expectProviderErrorMasked(t, store, claim)
}

func expectProviderErrorMasked(t *testing.T, store *memory, claim workloads.Claim) {
	t.Helper()

	service := credentialClaims(
		store,
		func(context.Context, string, string) (workloads.CredentialToken, error) {
			return workloads.CredentialToken{}, errTokenProvider
		},
	)

	list, err := service.Credentials(t.Context(), claim)
	if list != nil || !errors.Is(err, workloads.ErrCredentialsUnavailable) ||
		strings.Contains(err.Error(), errTokenProvider.Error()) {
		t.Errorf("provider failure: %v, %v", list, err)
	}
}

func TestCredentialStop(t *testing.T) {
	t.Parallel()

	store := oneInstance()
	ctx, claim := t.Context(), holder()

	setCredentialSpec(store, credentialSpec)

	_, err := claims(store).Claim(ctx, claim)
	if err != nil {
		t.Fatal(err)
	}

	service := credentialClaims(
		store,
		func(ctx context.Context, _, _ string) (workloads.CredentialToken, error) {
			err := reportService(
				store,
			).StopInstance(ctx, projectID, "a", "s", workloads.Terminate, time.Second)
			if err != nil {
				t.Fatal(err)
			}

			return workloads.NewCredentialToken("fixture token"), nil
		},
	)

	// A stop between reading the reference and returning the token wins.
	expectCredentialRefusal(t, service, claim)
	expectCredentialRefusal(t, service, claim)
}

func credentialClaims(store *memory, reader tokenReader) app.Claims {
	var deps app.Deps

	deps.Store = credentialRecords{store}

	if reader != nil {
		deps.CredentialTokens = reader
	}

	return app.NewClaims(deps)
}

func expectCredentialRefusal(t *testing.T, service app.Claims, claim workloads.Claim) {
	t.Helper()

	credentials, err := service.Credentials(t.Context(), claim)
	if credentials != nil || !errors.Is(err, workloads.ErrClaimRefused) {
		t.Fatalf("unexpected credentials answer: %v, %v", credentials, err)
	}
}

func setCredentialSpec(store *memory, spec workloads.StoredSpec) {
	record := store.workloads["a"]
	record.Spec = spec
	store.workloads["a"] = record
}
