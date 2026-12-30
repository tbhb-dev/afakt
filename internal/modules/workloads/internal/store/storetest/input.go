// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package storetest

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
)

func (member *testWorker) wants(start string) workloads.InputRequest {
	claim := member.claim(start)

	return workloads.InputRequest{
		StartID: start, WorkerID: claim.WorkerID, Run: claim.Run, Reservation: claim.Reservation,
	}
}

// withInput adds a reserved start with this input.
func (l reservations) withInput(
	ctx context.Context, t *testing.T, member *testWorker, data string,
) string {
	t.Helper()

	start := l.reserved(ctx, t, member)
	ref, err := l.upload(ctx, data)
	must(t, err)
	must(t, l.records.ReferInput(ctx, defaultProject, start, ref.ID))

	return start
}

// refusedInput expects no byte of the input.
func (l reservations) refusedInput(
	ctx context.Context, t *testing.T, request workloads.InputRequest, want error,
) {
	t.Helper()

	got, err := l.service.ReadInput(ctx, request)
	if !errors.Is(err, want) || len(got.Data) != 0 || got.Digest != "" {
		t.Errorf("got %d bytes and %v, want %v", len(got.Data), err, want)
	}
}

// Only the worker that has claimed a start gets its input, whole and checked.
func checkClaimedInput(t *testing.T, fixture reservations) {
	t.Helper()

	ctx := t.Context()
	mine, other := fixture.worker(t), fixture.worker(t)

	for _, data := range []string{strings.Repeat("i", domain.MaxInputSize), ""} {
		start := fixture.withInput(ctx, t, mine, data)
		request := mine.wants(start)

		// Before the claim.
		fixture.refusedInput(ctx, t, request, workloads.ErrInputRefused)
		claimWith(t, fixture.records, mine.claim(start))

		got, err := fixture.service.ReadInput(ctx, request)
		must(t, err)

		if string(got.Data) != data || got.Digest != domain.Digest([]byte(data)) {
			t.Errorf("got %d bytes of %d", len(got.Data), len(data))
		}

		older, number := request, request
		older.Run++
		number.Reservation++

		for _, refused := range []workloads.InputRequest{older, number, other.wants(start)} {
			fixture.refusedInput(ctx, t, refused, workloads.ErrInputRefused)
		}

		_, err = fixture.stop(ctx, start, time.Second)
		must(t, err)
		fixture.refusedInput(ctx, t, request, workloads.ErrInputRefused)
		must(t, fixture.end(ctx, mine.claim(start), exited(0)))
		fixture.refusedInput(ctx, t, request, workloads.ErrInputRefused)
	}

	checkMissingInput(t, fixture, mine)
}

// A start without an input says so, and a damaged or lost object is an error.
func checkMissingInput(t *testing.T, fixture reservations, mine *testWorker) {
	t.Helper()

	ctx := t.Context()
	start := fixture.reserved(ctx, t, mine)
	claimWith(t, fixture.records, mine.claim(start))
	fixture.refusedInput(ctx, t, mine.wants(start), workloads.ErrNoInput)
	fixture.refusedInput(ctx, t, mine.wants(startPrefix+"z"), workloads.ErrWorkloadNotFound)

	start = fixture.withInput(ctx, t, mine, "input")
	claimWith(t, fixture.records, mine.claim(start))

	_, err := fixture.database.ExecContext(ctx, `UPDATE workload_content SET digest=$2 WHERE id=
		(SELECT input_content_id FROM workload_starts WHERE id=$1)`,
		fixture.key("workload_start", start), domain.Digest(nil))
	must(t, err)
	fixture.refusedInput(ctx, t, mine.wants(start), workloads.ErrContentDamaged)

	for _, remove := range []bool{false, true} {
		// An object store of its own, so that only this input gets damaged.
		fixture.connect()

		start = fixture.withInput(ctx, t, mine, "other")
		claimWith(t, fixture.records, mine.claim(start))
		fixture.objects.damage(remove)
		fixture.refusedInput(ctx, t, mine.wants(start), workloads.ErrContentDamaged)
	}
}
