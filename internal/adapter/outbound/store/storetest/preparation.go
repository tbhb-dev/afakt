// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package storetest

import (
	"context"
	"errors"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/domain/worker"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

const (
	envSecret = "hunter2-made-up"
	specVCPUs = 4
	// spec has parts that a preparation must never show.
	privateSpec = `{"type":"job","resources":{"vcpus":4,"memory":"8GiB"},"repository":
		{"folder":"/home/someone/code"},"input":"private","containers":[{"name":"main",
		"image":"example.test/tools:1","command":["deploy"],
		"env":[{"name":"TOKEN","value":"` + envSecret + `"}]}]}`
)

// resolve records the digest of a start's image, as a later step will.
func (l *lifecycle) resolve(ctx context.Context, t *testing.T, start, digest string) {
	t.Helper()

	_, err := l.database.ExecContext(ctx, "UPDATE workload_starts SET image_digest=$2 WHERE id=$1",
		l.key("workload_start", start), digest)
	must(t, err)
}

func (l *lifecycle) describe(ctx context.Context, t *testing.T, start, document string) {
	t.Helper()

	_, err := l.database.ExecContext(ctx, "UPDATE workloads SET spec=$2 WHERE id=$1",
		l.key("workload", l.parents[start]), document)
	must(t, err)
}

// The worker that holds the reservation gets the image with its digest and the
// size, before and after its claim, and nothing else of the spec. Everyone else
// is refused before the image is looked at.
func checkPreparation(t *testing.T, fixture reservations) {
	t.Helper()

	ctx := t.Context()
	mine, other := fixture.worker(t), fixture.worker(t)
	start := fixture.reserved(ctx, t, mine)
	claim := mine.claim(start)
	fixture.describe(ctx, t, start, privateSpec)

	_, err := fixture.records.Preparation(ctx, claim)
	wantError(t, err, worker.ErrImageNotResolved)
	fixture.resolve(ctx, t, start, workload.Digest(nil))

	want := worker.Preparation{
		WorkloadID: "", Image: "example.test/tools:1", ImageDigest: workload.Digest(nil),
		VCPUs: specVCPUs, Memory: "8GiB", WorkspaceBytes: 0, ScratchBytes: 0,
	}

	for range 2 {
		got, err := fixture.records.Preparation(ctx, claim)
		must(t, err)

		if !strings.HasPrefix(got.WorkloadID, "workload_") {
			t.Errorf("the workload of the start: %q", got.WorkloadID)
		}

		want.WorkloadID = got.WorkloadID

		if got != want {
			t.Errorf("got %+v, want %+v", got, want)
		}

		claimWith(t, fixture.records, claim)
	}

	fixture.describe(ctx, t, start, `{"containers":"`+envSecret+`"}`)

	_, err = fixture.records.Preparation(ctx, claim)
	if err == nil || strings.Contains(err.Error(), envSecret) {
		t.Errorf("a broken spec: got %v", err)
	}

	// Without a digest, a refusal for the image would show that somebody looked.
	start = fixture.reserved(ctx, t, mine)
	older, run := mine.claim(start), mine.claim(start)
	older.Reservation++
	run.Run++

	for _, refused := range []worker.Claim{older, run, other.claim(start)} {
		_, err := fixture.records.Preparation(ctx, refused)
		if !errors.Is(err, worker.ErrClaimRefused) {
			t.Errorf("%+v: got %v", refused, err)
		}
	}

	_, err = fixture.records.Preparation(ctx, mine.claim(startPrefix+"z"))
	wantError(t, err, workload.ErrNotFound)
}
