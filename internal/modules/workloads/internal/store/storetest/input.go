// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package storetest

import (
	"context"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
)

const fixtureInput = "a prompt that only its command reads"

// Inputs checks the stored input of a workload: who can refer to it, who can
// read it, and how long it stays.
func Inputs(t *testing.T, fixture *contentFixture) {
	t.Helper()

	ctx := t.Context()
	life := &lifecycle{fixture}
	ref := fixture.input(ctx, t, fixtureInput)

	checkRefusedReferences(t, fixture, ref)

	request := createRequest("with-input")
	request.Spec.Containers[0].StdinContent = &ref

	// Other checks leave rows that can't be read, and a create reads every worker first.
	// So they're out of the way until it's done.
	const aside = "'2026-01-01T00:00:00.000000Z'"

	_, err := fixture.database.ExecContext(ctx,
		"UPDATE workers SET removed_at="+aside+" WHERE removed_at IS NULL")
	must(t, err)

	created, err := fixture.records.reports.CreateWorkload(ctx, request)
	must(t, err)

	checkInputStoredAgain(t, fixture, created)

	live := createRequest("with-live-input")
	live.Spec.Containers[0].Stdin = true
	live.Spec.Containers[0].StdinContent = &ref
	_, err = fixture.records.reports.CreateWorkload(ctx, live)
	wantError(t, err, workloads.ErrInvalidWorkload)

	live.Spec.Containers[0].StdinContent = nil
	liveCreated, err := fixture.records.reports.CreateWorkload(ctx, live)
	must(t, err)

	_, err = fixture.database.ExecContext(ctx,
		"UPDATE workers SET removed_at=NULL WHERE removed_at="+aside)
	must(t, err)

	member := life.worker(t)
	life.reserve(ctx, t, created.InstanceID, member, claimNumber)

	answer := claimWith(t, fixture.records, member.claim(created.InstanceID))
	if answer.Receipt.StdinContent == nil || *answer.Receipt.StdinContent != ref {
		t.Fatalf("the receipt names %+v, want %+v", answer.Receipt.StdinContent, ref)
	}

	checkInputReaders(t, life, created.InstanceID, member)
	checkInputStays(t, fixture, created.WorkloadID, ref)

	liveMember := life.worker(t)
	life.reserve(ctx, t, liveCreated.InstanceID, liveMember, claimNumber)
	liveClaim := liveMember.claim(liveCreated.InstanceID)

	for range 2 {
		receipt := claimWith(t, fixture.records, liveClaim).Receipt
		if !receipt.Stdin || receipt.StdinContent != nil {
			t.Fatalf("the claim didn't keep live input: %+v", receipt)
		}
	}
}

// A retry that stores the same input again recovers the workload of the first request,
// and one with another input conflicts with it.
func checkInputStoredAgain(
	t *testing.T, fixture *contentFixture, first workloads.CreatedWorkload,
) {
	t.Helper()

	ctx := t.Context()

	for input, want := range map[string]error{
		fixtureInput:     nil,
		"another prompt": workloads.ErrWorkloadRequestConflict,
	} {
		ref := fixture.input(ctx, t, input)
		request := createRequest("with-input")
		request.Spec.Containers[0].StdinContent = &ref

		again, err := fixture.records.reports.CreateWorkload(ctx, request)

		switch {
		case want != nil:
			wantError(t, err, want)
		case again != first:
			t.Fatalf("the same input again made %+v, want %+v: %v", again, first, err)
		}
	}
}

// input stores an input, as an upload does.
func (fixture *contentFixture) input(
	ctx context.Context, t *testing.T, data string,
) workloads.ContentRef {
	t.Helper()

	ref, err := fixture.service.StoreInput(
		ctx, int64(len(data)), domain.Digest([]byte(data)), strings.NewReader(data),
	)
	must(t, err)

	return ref
}

// Safety: no workload is created with a reference to content that isn't there, or
// that has another size or digest.
func checkRefusedReferences(t *testing.T, fixture *contentFixture, ref workloads.ContentRef) {
	t.Helper()

	longer, other, unknown := ref, ref, ref
	longer.Size++
	other.Digest = domain.Digest(nil)
	unknown.ID = "workload_content_01kc000000e008000000000009"

	for name, wrong := range map[string]workloads.ContentRef{
		"another size": longer, "another digest": other, "unknown": unknown,
		"no ID": {ID: "", Size: ref.Size, Digest: ref.Digest},
	} {
		request := createRequest("refused")
		request.Spec.Containers[0].StdinContent = &wrong

		created, err := fixture.records.reports.CreateWorkload(t.Context(), request)

		var none workloads.CreatedWorkload

		if err == nil || created != none {
			t.Errorf("%s: created %+v, %v", name, created, err)
		}
	}

	for name, upload := range map[string]struct {
		size   int64
		digest string
		want   error
	}{
		"too large":      {domain.MaxInputSize + 1, ref.Digest, workloads.ErrContentTooLarge},
		"another length": {ref.Size + 1, ref.Digest, workloads.ErrContentSize},
		"another digest": {ref.Size, domain.Digest(nil), workloads.ErrContentDigest},
	} {
		_, err := fixture.service.StoreInput(
			t.Context(), upload.size, upload.digest, strings.NewReader(fixtureInput),
		)
		if err == nil {
			t.Errorf("%s: stored", name)

			continue
		}

		wantError(t, err, upload.want)
	}

	_, err := fixture.service.StoreInput(t.Context(), domain.MaxInputSize, ref.Digest,
		strings.NewReader(strings.Repeat("a", domain.MaxInputSize+1)))
	wantError(t, err, workloads.ErrContentTooLarge)
}

// Safety: only the worker that holds the claim reads the input, and only while
// nobody has stopped the instance.
func checkInputReaders(t *testing.T, life *lifecycle, instance string, member *testWorker) {
	t.Helper()

	ctx := t.Context()
	claim := member.claim(instance)

	data, err := life.service.ReadInput(ctx, claim)
	must(t, err)

	if string(data) != fixtureInput {
		t.Fatalf("got the input %q", data)
	}

	reservation, sender := claim, claim
	reservation.Reservation++
	sender.WorkerID = life.worker(t).id

	for name, other := range map[string]workloads.Claim{
		"another reservation": reservation, anotherWorker: sender,
	} {
		data, err = life.service.ReadInput(ctx, other)
		if data != nil {
			t.Errorf("%s got the input", name)
		}

		if name == anotherWorker {
			wantError(t, err, workloads.ErrWorkloadNotFound)
		} else {
			wantError(t, err, workloads.ErrClaimRefused)
		}
	}

	// An object with other bytes is damaged, never a shorter or another answer.
	life.objects.mu.Lock()
	saved := map[string]object{}

	for name, stored := range life.objects.stored {
		saved[name] = stored
		life.objects.stored[name] = object{nuid: stored.nuid, data: stored.data[:1]}
	}

	life.objects.mu.Unlock()

	_, err = life.service.ReadInput(ctx, claim)
	wantError(t, err, workloads.ErrContentDamaged)

	life.objects.mu.Lock()
	life.objects.stored = saved
	life.objects.mu.Unlock()

	life.stopRequested(ctx, t, instance)

	_, err = life.service.ReadInput(ctx, claim)
	wantError(t, err, workloads.ErrClaimRefused)
}

func (l *lifecycle) stopRequested(ctx context.Context, t *testing.T, instance string) {
	t.Helper()

	_, err := l.database.ExecContext(ctx, `UPDATE workload_instances
		SET stop_requested_at=$2, stop_reason='requested' WHERE id=$1`,
		l.key("workload_instance", instance), l.instant(time.Now()))
	must(t, err)
}

// Safety: a sweep never deletes an input that a workload which hasn't ended
// refers to, however old it is. Liveness: once the workload has ended, the next
// sweep deletes it.
func checkInputStays(
	t *testing.T, fixture *contentFixture, workloadID string, ref workloads.ContentRef,
) {
	t.Helper()

	ctx := t.Context()
	key := fixture.key("workload_content", ref.ID)

	count := func() int {
		var records int

		must(t, fixture.database.QueryRowContext(ctx,
			"SELECT count(*) FROM workload_content WHERE id=$1", key).Scan(&records))

		return records
	}

	fixture.age(ctx, t, ref.ID)
	must(t, fixture.service.Sweep(ctx))

	if count() != 1 {
		t.Fatal("the sweep deleted the input of a workload that hasn't ended")
	}

	_, err := fixture.database.ExecContext(ctx,
		"UPDATE workloads SET state='terminated', ended_at=$2 WHERE id=$1",
		fixture.key("workload", workloadID), (&lifecycle{fixture}).instant(time.Now()))
	must(t, err)
	must(t, fixture.service.Sweep(ctx))

	if count() != 0 {
		t.Fatal("the input of an ended workload stayed")
	}
}
