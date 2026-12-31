// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app_test

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/app"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
)

// candidate reports one waiting instance and can make the first read of its
// locked row appear stale once.
type candidate struct {
	*memory

	stale bool
}

func (c *candidate) OldestWaitingInstance(
	context.Context,
	string,
	time.Time,
) (string, string, error) {
	if c.instances["s"].State == workloads.InstanceWaiting {
		return "s", "a", nil
	}

	return "", "", nil
}

func (c *candidate) LockInstance(ctx context.Context, id string) (domain.InstanceRecord, error) {
	instance, err := c.memory.LockInstance(ctx, id)
	if c.stale {
		c.stale = false
		instance.State = workloads.InstanceEnded
	}

	return instance, err
}

func TestReservationWakesReport(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		store := &candidate{memory: oneInstance(), stale: true}
		instance := store.instances["s"]
		instance.State, instance.WorkerID, instance.Reservation = workloads.InstanceWaiting, "", 0
		instance.ReservedAt = time.Time{}
		store.instances["s"] = instance

		record := store.records["w"]
		record.ReportedAt, record.Version = time.Now(), "test"
		record.Allocatable.Workloads = 1
		store.records["w"] = record

		service := reportService(store)
		report := record.Report
		report.Run, report.Sequence = 2, 2

		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()

		done := waitForReport(ctx, t, service, report)

		synctest.Wait()

		select {
		case <-done:
			t.Fatal("the worker returned before there was an offer")
		default:
		}

		took, err := service.ReserveNext(ctx, "w")
		if err != nil || !took || store.stale {
			t.Fatalf("a candidate changed before it was locked: reserved %t, %v", took, err)
		}

		synctest.Wait()

		requireReportAwake(t, done)
		checkReservationAnswer(t, service, report)

		// A fresh ReportService can also answer an offer from the store before
		// it has any in-memory notification for the worker.
		service = reportService(store)
		report.Sequence++

		done = waitForReport(ctx, t, service, report)

		synctest.Wait()

		requireReportAwake(t, done)
		checkReservationAnswer(t, service, report)
		assertInOrder(t, store.memory)
	})
}

// Safety: a cordoned worker gets no new reservation, and can still claim the one
// that it got before.
func TestReservationOfCordonedWorker(t *testing.T) {
	t.Parallel()

	store := &candidate{memory: oneInstance(), stale: false}
	instance := store.instances["s"]
	instance.State, instance.WorkerID, instance.Reservation = workloads.InstanceWaiting, "", 0
	instance.ReservedAt = time.Time{}
	store.instances["s"] = instance

	record := store.records["w"]
	record.ReportedAt, record.Version, record.Allocatable.Workloads = time.Now(), "test", 1
	record.Unschedulable = true
	store.records["w"] = record

	service := reportService(store)

	took, err := service.ReserveNext(t.Context(), "w")
	if err != nil || took {
		t.Fatalf("a cordoned worker: reserved %t, %v", took, err)
	}

	record.Unschedulable = false
	store.records["w"] = record

	took, err = service.ReserveNext(t.Context(), "w")
	if err != nil || !took {
		t.Fatalf("an open worker: reserved %t, %v", took, err)
	}

	record.Unschedulable = true
	store.records["w"] = record

	claim := holder()
	claim.Reservation = store.instances["s"].Reservation

	_, err = claims(store.memory).Claim(t.Context(), claim)
	if err != nil {
		t.Fatalf("claim by a worker that was cordoned after the reservation: %v", err)
	}
}

func waitForReport(
	ctx context.Context, t *testing.T, service *app.ReportService, report workloads.Report,
) <-chan bool {
	t.Helper()

	wait, err := service.Report(ctx, report)
	if err != nil {
		t.Fatal(err)
	}

	done := make(chan bool, 1)
	go func() { done <- wait() }()

	return done
}

func requireReportAwake(t *testing.T, done <-chan bool) {
	t.Helper()

	select {
	case removed := <-done:
		if removed {
			t.Fatal("the worker was removed")
		}
	default:
		t.Fatal("an outstanding reservation did not wake the report")
	}
}

func checkReservationAnswer(t *testing.T, service *app.ReportService, report workloads.Report) {
	t.Helper()

	answer, err := service.Answer(t.Context(), report)
	want := workloads.Offer{InstanceID: "s", Reservation: 1, Number: 1}

	if err != nil || answer.Control != 1 || len(answer.Reserved) != 1 ||
		answer.Reserved[0] != want {
		t.Errorf("got %+v, %v, want %+v", answer, err, want)
	}
}
