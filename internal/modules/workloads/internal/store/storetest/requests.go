// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package storetest

import (
	"context"
	"errors"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
)

// InstanceRequests checks, on a new database, that each end of an instance cuts
// its open requests once it's committed, and that nothing else does.
func InstanceRequests(t *testing.T, fresh Database) {
	t.Helper()

	database := OpenSQL(t, fresh.Driver, fresh.Path)
	fixture := &lifecycle{
		newContentFixture(t, fresh.Open(t), database, fresh.Driver == postgresDriver),
	}

	for name, check := range map[string]func(*testing.T, *lifecycle){
		"confirmed end": checkConfirmedEndCuts,
		"stop":          checkStopCuts,
		"refusal":       checkRefusalCuts,
		"removal":       checkRemovalCuts,
		"loss":          checkLossCuts,
		"no commit":     checkUncommittedEndKeeps,
	} {
		t.Run(name, func(t *testing.T) { check(t, fixture) })
	}
}

// openRequest is a request of an instance that's still open, with a hook on its
// end, as a handler has to unblock a read.
type openRequest struct {
	cause  func() error
	hooked <-chan struct{}
}

func (l *lifecycle) enter(t *testing.T, instance string) openRequest {
	t.Helper()

	ctx, done := l.records.requests.Enter(t.Context(), instance)
	t.Cleanup(done)

	hooked := make(chan struct{})

	context.AfterFunc(ctx, func() { close(hooked) })

	return openRequest{cause: func() error { return context.Cause(ctx) }, hooked: hooked}
}

// wantCut expects a request that the end of its instance has cut by now.
func wantCut(t *testing.T, request openRequest) {
	t.Helper()

	cause := request.cause()
	if !errors.Is(cause, workloads.ErrInstanceEnded) {
		t.Errorf("the request outlives its instance, with the cause %v", cause)

		return
	}

	<-request.hooked
}

func wantOpen(t *testing.T, requests ...openRequest) {
	t.Helper()

	for _, request := range requests {
		cause := request.cause()
		if cause != nil {
			t.Errorf("a request is cut without its instance's end: %v", cause)
		}
	}
}

// The worker's confirmation cuts. A repeated one changes nothing, also not the
// requests of the workload's next instance.
func checkConfirmedEndCuts(t *testing.T, fixture *lifecycle) {
	t.Helper()

	ctx := t.Context()
	mine, other := fixture.worker(t), fixture.worker(t)
	instance := fixture.claimed(ctx, t, mine)
	first, second := fixture.enter(t, instance), fixture.enter(t, instance)
	beside := fixture.enter(t, fixture.claimed(ctx, t, other))

	// An outcome alone isn't an end: the virtual machine may still run.
	must(t, fixture.record(ctx, mine.claim(instance), exited(0)))
	wantOpen(t, first, second, beside)

	must(t, fixture.end(ctx, mine.claim(instance), exited(0)))
	wantCut(t, first)
	wantCut(t, second)
	wantOpen(t, beside)

	// This one has entered, and its check of the record is still to come.
	late := fixture.enter(t, instance)
	newer := fixture.enter(t, fixture.again(ctx, t, mine, instance))

	must(t, fixture.end(ctx, mine.claim(instance), exited(1)))
	wantOpen(t, late, newer, beside)
}

// A stop ends an instance without a claim at once. A claimed one still works
// until its worker confirms.
func checkStopCuts(t *testing.T, fixture *lifecycle) {
	t.Helper()

	ctx := t.Context()
	mine, other := fixture.worker(t), fixture.worker(t)
	claimed := fixture.claimed(ctx, t, mine)
	beside := fixture.enter(t, claimed)
	stop := func(instance string) {
		t.Helper()

		_, err := fixture.records.StopInstance(
			ctx, defaultProject, fixture.parents[instance], instance, time.Second,
		)
		must(t, err)
	}

	for _, instance := range []string{
		fixture.instance(ctx, t), fixture.reserved(ctx, t, other),
	} {
		request := fixture.enter(t, instance)
		stop(instance)
		wantCut(t, request)

		late := fixture.enter(t, instance)
		stop(instance)
		wantOpen(t, late)
	}

	stop(claimed)
	stop(claimed)
	wantOpen(t, beside)
}

// A refusal that no other worker could get past ends the instance too.
func checkRefusalCuts(t *testing.T, fixture *lifecycle) {
	t.Helper()

	wantOpen(t, fixture.enterRefused(t, domain.ImageElsewhere))
	wantCut(t, fixture.enterRefused(t, domain.ImageNotFound))
}

// enterRefused has a worker refuse an instance with a request open.
func (l *lifecycle) enterRefused(t *testing.T, reason string) openRequest {
	t.Helper()

	mine := l.worker(t)
	instance := l.reserved(t.Context(), t, mine)
	request := l.enter(t, instance)

	must(t, l.records.Refuse(t.Context(), workloads.Refusal{
		Claim: mine.claim(instance), Reason: reason, Message: "",
	}))

	return request
}

// A removal ends what the worker has claimed, and what waits for it. Refused
// without force, it cuts nothing.
func checkRemovalCuts(t *testing.T, fixture *lifecycle) {
	t.Helper()

	ctx := t.Context()
	mine, second, other := fixture.worker(t), fixture.worker(t), fixture.worker(t)
	claimed := fixture.enter(t, fixture.claimed(ctx, t, mine))
	reserved := fixture.enter(t, fixture.reserved(ctx, t, second))
	beside := fixture.enter(t, fixture.claimed(ctx, t, other))

	fixture.refused(ctx, t, mine)
	wantOpen(t, claimed, reserved, beside)

	fixture.force(ctx, t, mine)
	wantCut(t, claimed)
	wantOpen(t, reserved, beside)

	// Nothing is lost with a worker that only has a reservation.
	must(t, fixture.remove(ctx, second))
	wantCut(t, reserved)
	wantOpen(t, beside)
}

// A report that no longer has a claimed instance ends it as lost. The same
// report again, and one that has it, cut nothing.
func checkLossCuts(t *testing.T, fixture *lifecycle) {
	t.Helper()

	ctx := t.Context()
	mine, other := fixture.worker(t), fixture.worker(t)
	gone := fixture.claimed(ctx, t, mine)
	lost, beside := fixture.enter(t, gone), fixture.enter(t, fixture.claimed(ctx, t, other))
	control := fixture.control(ctx, t, mine)

	fixture.deliver(ctx, t, mine.complete(control, entry(gone)))
	wantOpen(t, lost, beside)

	report := mine.complete(control)
	fixture.deliver(ctx, t, report)
	wantCut(t, lost)
	wantOpen(t, beside)

	late := fixture.enter(t, gone)

	fixture.deliver(ctx, t, report)
	fixture.deliver(ctx, t, mine.complete(control))
	wantOpen(t, late, beside)
}

var errRolledBack = errors.New("roll back")

// Nothing is cut before the commit, and nothing by a transaction that rolls
// back. An end can't be written where nothing would cut.
func checkUncommittedEndKeeps(t *testing.T, fixture *lifecycle) {
	t.Helper()

	ctx := t.Context()
	mine := fixture.worker(t)
	instance := fixture.claimed(ctx, t, mine)
	request := fixture.enter(t, instance)
	end := func(ctx context.Context) (domain.InstanceRecord, error) {
		locked, err := fixture.records.LockInstance(ctx, instance)
		ended, _ := domain.End(locked, domain.Lost(""), time.Now())

		return ended, errors.Join(err)
	}
	err := fixture.records.InTx(ctx, func(ctx context.Context) error {
		ended, err := end(ctx)
		must(t, err)
		must(t, fixture.records.SaveInstance(ctx, ended))
		wantOpen(t, request)

		return errRolledBack
	})
	wantError(t, err, errRolledBack)
	wantOpen(t, request)

	ended, err := end(ctx)
	must(t, err)

	if fixture.records.SaveInstance(ctx, ended) == nil {
		t.Error("saved an end outside the transaction that cuts its requests")
	}

	if state := fixture.read(ctx, t, instance).State; state != workloads.InstanceClaimed {
		t.Errorf("the instance is %s after an end that nothing could cut for", state)
	}

	wantOpen(t, request)
}
