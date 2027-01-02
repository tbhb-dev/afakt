// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package storetest

import (
	"context"
	"encoding/json/v2"
	"slices"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
)

const (
	jobCPUs          = 2
	readyCPUs        = 4
	readyMemoryBytes = 16 << 30
	secondControl    = 2
	retryControl     = 3
	retryReservation = 2
)

// Scheduling checks create and reservation against an empty database.
func Scheduling(t *testing.T, fresh Database) {
	t.Helper()

	first, second := fresh.Open(t), fresh.Open(t)
	database := OpenSQL(t, fresh.Driver, fresh.Path)
	fixture := &lifecycle{newContentFixture(t, first, database, fresh.Driver == postgresDriver)}

	ineligible := seedIneligible(t, fixture)
	one, two := checkCreate(t, fixture)
	worker := fixture.worker(t)
	makeReady(t, first, worker)
	claim := checkOneReservation(t, fixture, second, worker, one, two, ineligible)
	checkReserveAfterRetry(t, fixture, worker, claim, one, two)
	checkProfileKept(t, fixture, first, one)
}

const primaryProfile = "claude-code:primary"

func createRequest(name string) workloads.CreateWorkloadRequest {
	return workloads.CreateWorkloadRequest{
		ProjectID: defaultProject, Name: name, RequestKey: name, TTL: time.Hour,
		Spec: workloads.JobSpec{
			Type: "job", Resources: workloads.JobResources{VCPUs: jobCPUs, Memory: "8GiB"},
			Containers: []workloads.JobContainer{{
				Name: "main", Image: "example.test/tools@" + domain.Digest(nil),
				Command: []string{"claude", "--print", "hello"}, Stdin: false, StdinContent: nil,
			}},
			LLMProfile: primaryProfile, Credentials: nil, Workspace: nil,
		},
	}
}

func (l *lifecycle) create(t *testing.T, name string) workloads.CreatedWorkload {
	t.Helper()

	created, err := l.records.reports.CreateWorkload(t.Context(), createRequest(name))
	must(t, err)

	l.parents[created.InstanceID] = created.WorkloadID

	return created
}

func seedIneligible(t *testing.T, fixture *lifecycle) map[string]workloads.InstanceState {
	t.Helper()

	ctx := t.Context()
	ended := fixture.create(t, "ended")
	_, err := fixture.records.StopInstance(
		ctx,
		defaultProject,
		ended.WorkloadID,
		ended.InstanceID,
		time.Second,
	)
	must(t, err)

	stopped := fixture.create(t, "stopped")
	_, err = fixture.database.ExecContext(ctx, `UPDATE workload_instances
		SET stop_requested_at=created_at, stop_reason='user-request' WHERE id=$1`,
		fixture.key("workload_instance", stopped.InstanceID))
	must(t, err)

	terminating := fixture.create(t, "terminating")
	_, err = fixture.database.ExecContext(
		ctx,
		`UPDATE workloads SET state='terminating' WHERE id=$1`,
		fixture.key("workload", terminating.WorkloadID),
	)
	must(t, err)

	requested := fixture.create(t, "termination-requested")
	_, err = fixture.database.ExecContext(
		ctx,
		`UPDATE workloads SET termination_requested_at=created_at
		WHERE id=$1`,
		fixture.key("workload", requested.WorkloadID),
	)
	must(t, err)

	return map[string]workloads.InstanceState{
		ended.InstanceID:       workloads.InstanceEnded,
		stopped.InstanceID:     workloads.InstanceWaiting,
		terminating.InstanceID: workloads.InstanceWaiting,
		requested.InstanceID:   workloads.InstanceWaiting,
	}
}

func checkCreate(
	t *testing.T,
	fixture *lifecycle,
) (workloads.CreatedWorkload, workloads.CreatedWorkload) {
	t.Helper()

	ctx, service := t.Context(), fixture.records.reports
	request := createRequest("first")

	bad := createRequest("without-digest")
	bad.Spec.Containers[0].Image = "example.test/tools:latest"
	_, err := service.CreateWorkload(ctx, bad)
	wantError(t, err, workloads.ErrImageNotResolved)

	bad = createRequest("without-key")
	bad.RequestKey = ""

	_, err = service.CreateWorkload(ctx, bad)
	wantError(t, err, workloads.ErrInvalidWorkload)

	one := fixture.create(t, request.Name)
	checkCreateReplay(t, fixture, request, one)

	two := fixture.create(t, "second")

	for _, created := range []workloads.CreatedWorkload{one, two} {
		got := fixture.read(ctx, t, created.InstanceID)
		record, err := fixture.records.Record(ctx, defaultProject, created.WorkloadID)
		must(t, err)

		var command []string

		must(t, json.Unmarshal([]byte(got.Command), &command))

		if got.State != workloads.InstanceWaiting || got.WorkerID != "" || got.Reservation != 0 ||
			record.State != workloads.WorkloadWaiting || !slices.Equal(command, []string{"claude", "--print", "hello"}) {
			t.Fatalf("create recorded %+v and %+v", got, record)
		}
	}

	return one, two
}

func checkCreateReplay(
	t *testing.T,
	fixture *lifecycle,
	request workloads.CreateWorkloadRequest,
	one workloads.CreatedWorkload,
) {
	t.Helper()

	ctx, service := t.Context(), fixture.records.reports
	again, err := service.CreateWorkload(ctx, request)
	must(t, err)

	if again != one {
		t.Fatalf("a retry created %+v, want %+v", again, one)
	}

	request.Name = "different"
	_, err = service.CreateWorkload(ctx, request)
	wantError(t, err, workloads.ErrWorkloadRequestConflict)

	var count int

	must(
		t,
		fixture.database.QueryRowContext(ctx, "SELECT count(*) FROM workloads WHERE name='different'").
			Scan(&count),
	)

	if count != 0 {
		t.Fatal("a workload remained after its first instance failed to insert")
	}

	request = createRequest("first")
	request.RequestKey = "other-key"
	_, err = service.CreateWorkload(ctx, request)
	wantError(t, err, workloads.ErrWorkloadNameInUse)
}

func makeReady(t *testing.T, server *Server, worker *testWorker) {
	t.Helper()

	// Save readiness directly to let the two scheduling transactions race.
	ctx := t.Context()
	worker.report.Allocatable = workloads.WorkerResources{
		CPUs:        readyCPUs,
		MemoryBytes: readyMemoryBytes,
		Workloads:   1,
	}
	worker.report.Complete = true
	report := worker.next()

	must(t, server.InTx(ctx, func(ctx context.Context) error {
		_, err := server.LockWorker(ctx, worker.id)
		if err != nil {
			return err
		}

		return server.SaveWorker(ctx, report)
	}))
}

func checkOneReservation(
	t *testing.T, fixture *lifecycle, second *Server, worker *testWorker,
	one, two workloads.CreatedWorkload, ineligible map[string]workloads.InstanceState,
) workloads.Claim {
	t.Helper()

	type result struct {
		took bool
		err  error
	}

	ctx := t.Context()
	servers := []*Server{fixture.records, second}
	goAhead := make(chan struct{})
	done := make(chan result, len(servers))

	for _, server := range servers {
		go func() {
			<-goAhead

			took, err := server.reports.ReserveNext(ctx, worker.id)
			done <- result{took, err}
		}()
	}

	close(goAhead)

	left, right := <-done, <-done
	must(t, left.err)
	must(t, right.err)

	if left.took == right.took {
		t.Fatalf("two attempts reserved %t and %t, want one reservation", left.took, right.took)
	}

	for instance, state := range ineligible {
		got := fixture.read(ctx, t, instance)
		if got.State != state || got.Reservation != 0 {
			t.Fatalf("an ineligible instance changed to %+v", got)
		}
	}

	if waiting := fixture.read(ctx, t, two.InstanceID); waiting.State != workloads.InstanceWaiting {
		t.Fatalf("the second instance became %+v before the first released its slot", waiting)
	}

	requireOffer(t, fixture.records, worker.report, workloads.Offer{
		InstanceID: one.InstanceID, Reservation: 1, Number: 1,
	})

	return workloads.Claim{
		InstanceID:  one.InstanceID,
		WorkerID:    worker.id,
		Run:         worker.report.Run,
		Reservation: 1,
	}
}

func checkReserveAfterRetry(
	t *testing.T, fixture *lifecycle, worker *testWorker, claim workloads.Claim,
	one, two workloads.CreatedWorkload,
) {
	t.Helper()

	ctx, server := t.Context(), fixture.records
	refusal := workloads.Refusal{Claim: claim, Reason: domain.RegistryUnreachable, Message: ""}
	must(t, server.Refuse(ctx, refusal))

	got := fixture.read(ctx, t, one.InstanceID)
	if got.State != workloads.InstanceWithdrawn || !got.RetryAfter.After(time.Now()) {
		t.Fatalf("withdrawal left %+v", got)
	}

	fixture.send(ctx, t, worker)
	requireOffer(
		t,
		server,
		worker.report,
		workloads.Offer{InstanceID: two.InstanceID, Reservation: 1, Number: secondControl},
	)

	_, err := server.StopInstance(ctx, defaultProject, two.WorkloadID, two.InstanceID, time.Second)
	must(t, err)

	// Move the retry just into the past without sleeping for the backoff.
	_, err = fixture.database.ExecContext(
		ctx,
		"UPDATE workload_instances SET retry_after=created_at WHERE id=$1",
		fixture.key("workload_instance", one.InstanceID),
	)
	must(t, err)

	fixture.send(ctx, t, worker)
	requireOffer(
		t,
		server,
		worker.report,
		workloads.Offer{
			InstanceID:  one.InstanceID,
			Reservation: retryReservation,
			Number:      retryControl,
		},
	)

	_, err = server.Claim(ctx, claim)
	wantError(t, err, workloads.ErrClaimRefused)

	claim.Reservation++

	receipt := claimWith(t, server, claim).Receipt
	if receipt.Control != 4 || receipt.LLMProfile != primaryProfile {
		t.Errorf("after retry the claim got %+v", receipt)
	}

	third := fixture.create(t, "another-start")
	if got := fixture.read(ctx, t, third.InstanceID); got.State != workloads.InstanceWaiting {
		t.Errorf("a claimed instance did not hold its slot: %+v", got)
	}

	checkReservedConstraint(t, fixture, worker, third)
}

// The instance keeps the profile that it started with, whatever the workload's
// spec says by now.
func checkProfileKept(
	t *testing.T, fixture *lifecycle, server *Server, created workloads.CreatedWorkload,
) {
	t.Helper()

	_, err := fixture.database.ExecContext(t.Context(), "UPDATE workloads SET spec=$2 WHERE id=$1",
		fixture.key("workload", created.WorkloadID), `{"llmProfile":"claude-code:secondary"}`)
	must(t, err)

	current, err := server.Current(t.Context(), created.WorkloadID, 1)
	must(t, err)

	if current.LLMProfile != primaryProfile {
		t.Errorf("after a change of the spec, the instance has %q", current.LLMProfile)
	}
}

func requireOffer(t *testing.T, server *Server, report workloads.Report, want workloads.Offer) {
	t.Helper()

	answer, err := server.ReportAnswer(t.Context(), report)
	must(t, err)

	if answer.Control != want.Number || len(answer.Reserved) != 1 || answer.Reserved[0] != want {
		t.Fatalf("got %+v, want offer %+v", answer, want)
	}
}

func checkReservedConstraint(
	t *testing.T,
	fixture *lifecycle,
	worker *testWorker,
	third workloads.CreatedWorkload,
) {
	t.Helper()

	const reserve = `UPDATE workload_instances SET state='reserved', worker_id=$2,
		reservation_no=1, reserved_at=created_at WHERE id=$1`

	ctx := t.Context()

	// Bypass the scheduler deliberately to check that the database also rejects
	// two pending offers to the same worker.
	_, err := fixture.database.ExecContext(
		ctx,
		reserve,
		fixture.key("workload_instance", third.InstanceID),
		worker.key,
	)
	must(t, err)

	extra := fixture.create(t, "constraint")
	_, err = fixture.database.ExecContext(
		ctx,
		reserve,
		fixture.key("workload_instance", extra.InstanceID),
		worker.key,
	)

	if err == nil || !strings.Contains(strings.ToLower(err.Error()), "unique") {
		t.Errorf("two pending reservations produced %v", err)
	}
}
