// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app_test

// The refusals of [app.Claims.ClaimCredentials], which finds credentials by a claim.

import (
	"context"
	"errors"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/app"
)

func (r credentialRecords) ReadCredentials(
	_ context.Context, claim workloads.Claim,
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

func TestClaimCredentialsRefusals(t *testing.T) {
	t.Parallel()

	var reads int

	ctx, store := t.Context(), oneInstance()
	setCredentialSpec(store, credentialSpec)

	service := credentialClaims(store,
		func(context.Context, string, string) (workloads.CredentialToken, error) {
			reads++

			return workloads.NewCredentialToken("fixture token"), nil
		})

	_, err := service.Claim(ctx, holder())
	if err != nil {
		t.Fatal(err)
	}

	expectClaimCredentials(t, service, holder())

	for _, claim := range []workloads.Claim{
		{InstanceID: "s", WorkerID: "x", Run: 2, Reservation: 1}, // Another worker.
		{InstanceID: "s", WorkerID: "w", Run: 2, Reservation: 2}, // Another reservation.
		{InstanceID: "s", WorkerID: "w", Run: 1, Reservation: 1}, // An earlier run.
	} {
		expectClaimRefused(t, service, claim)
	}

	// The run that started again gets them, and the run before it no longer does.
	restarted := holder()
	restarted.Run++
	row := store.rows["w"]
	row.Run = restarted.Run
	store.rows["w"] = row

	expectClaimRefused(t, service, holder())
	expectClaimCredentials(t, service, restarted)

	if reads != 2 {
		t.Fatalf("the secrets port was called %d times, want only for the two that hold", reads)
	}
}

func TestClaimCredentialsStop(t *testing.T) {
	t.Parallel()

	store := oneInstance()
	ctx, claim := t.Context(), holder()

	setCredentialSpec(store, credentialSpec)

	_, err := claims(store).Claim(ctx, claim)
	if err != nil {
		t.Fatal(err)
	}

	service := credentialClaims(store,
		func(ctx context.Context, _, _ string) (workloads.CredentialToken, error) {
			err := reportService(store).StopInstance(ctx, projectID, "a", "s", time.Second)
			if err != nil {
				t.Fatal(err)
			}

			return workloads.NewCredentialToken("fixture token"), nil
		})

	// A stop that arrives while the secrets store answers wins, and stays.
	expectClaimRefused(t, service, claim)
	expectClaimRefused(t, service, claim)
}

func expectClaimCredentials(t *testing.T, service app.Claims, claim workloads.Claim) {
	t.Helper()

	credentials, err := service.ClaimCredentials(t.Context(), claim)
	if err != nil || len(credentials) != 1 || credentials[0].Kind != workloads.GitHubTokenKind {
		t.Fatalf("got %v, %v", credentials, err)
	}
}

func expectClaimRefused(t *testing.T, service app.Claims, claim workloads.Claim) {
	t.Helper()

	credentials, err := service.ClaimCredentials(t.Context(), claim)
	if credentials != nil || !errors.Is(err, workloads.ErrClaimRefused) {
		t.Errorf("%+v got %v, %v, want a refusal", claim, credentials, err)
	}
}
