// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package storetest

import (
	"context"
	"reflect"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
)

func (member *testWorker) refusal(instance, reason string, number int) workloads.Refusal {
	claim := member.claim(instance)
	claim.Reservation = int64(max(number, 1))

	return workloads.Refusal{Claim: claim, Reason: reason, Message: "no space\x1b[2J"}
}

// near says whether an instant is this far from now, within a few seconds.
func near(instant time.Time, ahead time.Duration) bool {
	off := time.Until(instant) - ahead

	return off > -10*time.Second && off < time.Second
}

func checkRefusals(t *testing.T, fixture reservations) {
	t.Helper()

	checkPermanentRefusal(t, fixture)
	checkPassingRefusal(t, fixture)
	checkRetryDelays(t, fixture)
	checkRefusalBesideClaim(t, fixture)
}

// refuseTwice sends one refusal and then again, and expects the same instance.
func (l reservations) refuseTwice(
	ctx context.Context, t *testing.T, refusal workloads.Refusal,
) workloads.Instance {
	t.Helper()

	must(t, l.records.Refuse(ctx, refusal))
	first := l.read(ctx, t, refusal.InstanceID)
	must(t, l.second.Refuse(ctx, refusal))

	if again := l.read(ctx, t, refusal.InstanceID); !reflect.DeepEqual(again, first) {
		t.Errorf("a repeated refusal changed the instance from %+v to %+v", first, again)
	}

	return first
}

func checkPermanentRefusal(t *testing.T, fixture reservations) {
	t.Helper()

	ctx := t.Context()
	mine := fixture.worker(t)
	instance := fixture.reserved(ctx, t, mine)

	got := fixture.refuseTwice(ctx, t, mine.refusal(instance, domain.ImageNotFound, claimNumber))
	if got.State != workloads.InstanceEnded || got.Outcome != workloads.OutcomeFailed ||
		got.Reason != domain.ImageNotFound || got.RefusalReason != domain.ImageNotFound ||
		got.Refusals != 0 || !got.RetryAfter.IsZero() ||
		got.Stdout.State() != workloads.StreamEmpty {
		t.Errorf("got %+v", got)
	}

	if taken := fixture.room(ctx, t, mine); taken != 0 {
		t.Errorf("a failed instance takes %d rooms", taken)
	}
}

func checkPassingRefusal(t *testing.T, fixture reservations) {
	t.Helper()

	ctx := t.Context()
	mine := fixture.worker(t)

	for _, reason := range []string{domain.DiskFull, "something-new"} {
		instance := fixture.reserved(ctx, t, mine)
		before := fixture.read(ctx, t, instance)
		got := fixture.refuseTwice(ctx, t, mine.refusal(instance, reason, claimNumber))

		if got.State != workloads.InstanceWithdrawn || got.RefusalReason != reason ||
			got.RefusedBy != mine.report.Name || got.RefusalMessage != "no space [2J" ||
			got.Refusals != 1 || !near(got.RetryAfter, time.Minute) || !got.Age.Equal(before.Age) ||
			got.Outcome != "" {
			t.Errorf("%s: got %+v", reason, got)
		}

		checkWithdrawn(t, fixture, mine, instance)
	}
}

// checkWithdrawn expects that a withdrawn instance takes no claim and no room.
func checkWithdrawn(t *testing.T, fixture reservations, mine *testWorker, instance string) {
	t.Helper()

	ctx := t.Context()
	_, err := fixture.records.Claim(ctx, mine.claim(instance))
	wantError(t, err, workloads.ErrClaimRefused)

	if taken := fixture.room(ctx, t, mine); taken != 0 {
		t.Errorf("a withdrawn instance takes %d rooms", taken)
	}
}

// The delay doubles up to ten minutes, and is the same for a server that reads
// it after a restart.
func checkRetryDelays(t *testing.T, fixture reservations) {
	t.Helper()

	ctx := t.Context()
	mine := fixture.worker(t)
	instance := fixture.instance(ctx, t)

	for index, minutes := range []int{1, 2, 4, 8, 10, 10} {
		number := index + 1
		fixture.reserve(ctx, t, instance, mine, number)
		must(t, fixture.records.Refuse(ctx, mine.refusal(instance, domain.DiskFull, number)))
		got := fixture.read(ctx, t, instance)

		again, err := fixture.second.ReadInstance(ctx, defaultProject,
			fixture.parents[instance], instance)
		must(t, err)

		if got.Refusals != number || !near(got.RetryAfter, time.Duration(minutes)*time.Minute) ||
			!again.RetryAfter.Equal(got.RetryAfter) {
			t.Errorf("try %d: %d refusals, retry at %s", number, got.Refusals, got.RetryAfter)
		}
	}

	// A late refusal of an earlier reservation changes nothing.
	const last, earlier = 7, 6

	fixture.reserve(ctx, t, instance, mine, last)
	before := fixture.read(ctx, t, instance)
	wantError(t, fixture.records.Refuse(ctx, mine.refusal(instance, domain.ImageNotFound, earlier)),
		workloads.ErrClaimRefused)

	if after := fixture.read(ctx, t, instance); !reflect.DeepEqual(after, before) {
		t.Errorf("an old refusal changed the instance to %+v", after)
	}
}

func checkRefusalBesideClaim(t *testing.T, fixture reservations) {
	t.Helper()

	ctx := t.Context()
	mine := fixture.worker(t)

	// The claim is first: the refusal changes nothing.
	for _, reason := range []string{domain.DiskFull, domain.ImageNotFound} {
		instance := fixture.reserved(ctx, t, mine)
		claimWith(t, fixture.records, mine.claim(instance))
		before := fixture.read(ctx, t, instance)

		wantError(t, fixture.records.Refuse(ctx, mine.refusal(instance, reason, claimNumber)),
			workloads.ErrClaimRefused)

		if after := fixture.read(ctx, t, instance); !reflect.DeepEqual(after, before) {
			t.Errorf("%s after a claim: %+v", reason, after)
		}
	}

	// The refusal is first: the claim gets nothing to boot with.
	instance := fixture.reserved(ctx, t, mine)
	must(t, fixture.records.Refuse(ctx, mine.refusal(instance, domain.DiskFull, claimNumber)))

	_, err := fixture.records.Claim(ctx, mine.claim(instance))
	wantError(t, err, workloads.ErrClaimRefused)

	instance = fixture.reserved(ctx, t, mine)
	must(t, fixture.records.Refuse(ctx, mine.refusal(instance, domain.ImageNotFound, claimNumber)))

	if answer := claimWith(t, fixture.records, mine.claim(instance)); answer.Ended == nil {
		t.Errorf("a claim after the instance failed: %+v", answer)
	}

	// Both at once: exactly one of them takes.
	for range 10 {
		instance = fixture.reserved(ctx, t, mine)
		refused := make(chan error, 1)

		go func() {
			refused <- fixture.second.Refuse(ctx, mine.refusal(instance, domain.DiskFull, claimNumber))
		}()

		_, claimErr := fixture.records.Claim(ctx, mine.claim(instance))
		refuseErr := <-refused

		if (claimErr == nil) == (refuseErr == nil) {
			t.Fatalf("claim: %v, refusal: %v", claimErr, refuseErr)
		}
	}
}
