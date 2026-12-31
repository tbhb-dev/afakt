// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package storetest

import (
	"context"
	"errors"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
)

const (
	envSecret = "hunter2-made-up"
	specVCPUs = 4
	// The sizes that privateSpec keeps, which aren't the defaults.
	specWorkspace = 128 << 30
	specScratch   = 2 << 30
	// spec has parts that a preparation must never show.
	privateSpec = `{"type":"job","resources":{"vcpus":4,"memory":"8GiB",
		"disks":{"workspace":"128GiB","scratch":"2GiB"}},"repository":
		{"folder":"/home/someone/code"},"input":"private","containers":[{"name":"main",
		"image":"example.test/tools:1","command":["deploy"],
		"env":[{"name":"TOKEN","value":"` + envSecret + `"}]}]}`
)

// resolve records the digest of an instance's image, as a later step will.
func (l *lifecycle) resolve(ctx context.Context, t *testing.T, instance, digest string) {
	t.Helper()

	_, err := l.database.ExecContext(
		ctx,
		"UPDATE workload_instances SET image_digest=$2 WHERE id=$1",
		l.key("workload_instance", instance),
		digest,
	)
	must(t, err)
}

func (l *lifecycle) describe(ctx context.Context, t *testing.T, instance, document string) {
	t.Helper()

	_, err := l.database.ExecContext(ctx, "UPDATE workloads SET spec=$2 WHERE id=$1",
		l.key("workload", l.parents[instance]), document)
	must(t, err)
}

// The worker that holds the reservation gets the image with its digest and the
// size, before and after its claim, and nothing else of the spec. Everyone else
// is refused before the image is looked at.
func checkPreparation(t *testing.T, fixture reservations) {
	t.Helper()

	ctx := t.Context()
	mine, other := fixture.worker(t), fixture.worker(t)
	instance := fixture.reserved(ctx, t, mine)
	claim := mine.claim(instance)
	fixture.describe(ctx, t, instance, privateSpec)

	_, err := fixture.records.Preparation(ctx, claim)
	wantError(t, err, workloads.ErrImageNotResolved)
	fixture.resolve(ctx, t, instance, domain.Digest(nil))

	want := workloads.Preparation{
		WorkloadID:     fixture.parents[instance],
		Image:          "example.test/tools:1",
		ImageDigest:    domain.Digest(nil),
		VCPUs:          specVCPUs,
		Memory:         "8GiB",
		WorkspaceBytes: specWorkspace,
		ScratchBytes:   specScratch,
	}

	for range 2 {
		got, err := fixture.records.Preparation(ctx, claim)
		must(t, err)

		if got != want {
			t.Errorf("got %+v, want %+v", got, want)
		}

		claimWith(t, fixture.records, claim)
	}

	checkNextInstance(t, fixture, mine, instance, want)
	fixture.describe(ctx, t, instance, `{"containers":"`+envSecret+`"}`)

	_, err = fixture.records.Preparation(ctx, claim)
	if err == nil || strings.Contains(err.Error(), envSecret) {
		t.Errorf("a broken spec: got %v", err)
	}

	// Without a digest, a refusal for the image would show that somebody looked.
	instance = fixture.reserved(ctx, t, mine)
	older, run := mine.claim(instance), mine.claim(instance)
	older.Reservation++
	run.Run++

	for _, refused := range []workloads.Claim{older, run, other.claim(instance)} {
		_, err := fixture.records.Preparation(ctx, refused)
		if !errors.Is(err, workloads.ErrClaimRefused) {
			t.Errorf("%+v: got %v", refused, err)
		}
	}

	_, err = fixture.records.Preparation(ctx, mine.claim(instancePrefix+"z"))
	wantError(t, err, workloads.ErrWorkloadNotFound)
}

// The next instance of a workload gets the same sizes as the first one.
func checkNextInstance(
	t *testing.T, fixture reservations, mine *testWorker, first string, want workloads.Preparation,
) {
	t.Helper()

	ctx := t.Context()
	_, err := fixture.database.ExecContext(ctx, `UPDATE workload_instances SET state='ended',
		ended_at=created_at, outcome='stopped' WHERE id=$1`, fixture.key("workload_instance", first))
	must(t, err)

	// An ID that no other check uses.
	next := "workload_instance_01kd000000e008000000000001"
	must(t, InsertInstance(ctx, fixture.database, fixture.key("workload_instance", next),
		fixture.key("workload", fixture.parents[first]), "next", `["true"]`))
	fixture.parents[next] = fixture.parents[first]
	fixture.reserve(ctx, t, next, mine, claimNumber+1)
	fixture.resolve(ctx, t, next, domain.Digest(nil))

	claim := mine.claim(next)
	claim.Reservation = claimNumber + 1

	got, err := fixture.records.Preparation(ctx, claim)
	must(t, err)

	if got != want {
		t.Errorf("the next instance got %+v, want %+v", got, want)
	}

	// What follows looks at the first instance again.
	_, err = fixture.database.ExecContext(ctx, `UPDATE workload_instances SET state='ended',
		ended_at=created_at, outcome='stopped' WHERE id=$1`, fixture.key("workload_instance", next))
	must(t, err)
}
