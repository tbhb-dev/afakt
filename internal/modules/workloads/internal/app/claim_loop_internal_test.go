// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
)

func TestWorkerClaimAndRecover(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	now := time.Now()
	server, disk := new(workerServer), new(workerDisk)
	server.dir, disk.dir = dir, dir
	server.offer.Reserved = []workloads.Offer{
		{StartID: "one", Reservation: 7, Number: 12},
		{StartID: "two", Reservation: 4, Number: 13},
	}
	server.offer.Control = 13
	server.receipt.Command, server.receipt.LLMProfile = []string{"printf", "worker ready"}, "provider:profile"
	server.receipt.Deadline = now.Add(time.Hour)

	sender := loopClaim()
	loop := workerLoop(disk, server)
	workerReport(t, loop, sender)

	// A published folder can be visible before its writer has finished.
	published, committed := make(chan struct{}), make(chan struct{})
	disk.intentWritten = func() { close(published); <-committed }
	loop.pass(t.Context(), &sender)
	<-published
	loop.pass(t.Context(), &sender)

	loop.work.mu.Lock()
	_, claimedEarly := loop.work.entries["claim "+filepath.Join(dir, "one")]
	loop.work.mu.Unlock()
	close(committed)
	loop.work.wait()

	if claimedEarly {
		t.Fatal("a claim was scheduled before the intent write returned")
	}

	workerPass(t, loop, &sender)

	if len(server.claims) != 1 || disk.boots != 0 {
		t.Fatalf("before the receipt: claims %v, boots %d", server.claims, disk.boots)
	}

	// Recover the same intent after the server saved the claim and lost its reply.
	sender.Run++
	loop = workerLoop(disk, server)
	server.offer.Reserved = server.offer.Reserved[1:]
	workerReport(t, loop, sender)
	workerPass(t, loop, &sender)
	workerPass(t, loop, &sender)
	workerPass(t, loop, &sender)

	claim := server.claims[0]
	claim.Run = sender.Run

	if !slices.Equal(server.claims, []workloads.Claim{server.claims[0], claim}) || disk.boots != 1 {
		t.Fatalf("after receipt: claims %v, boots %d", server.claims, disk.boots)
	}

	record, err := readWorkerRecords(filepath.Join(dir, "one"))
	if err != nil || !record.Receipt.Deadline.Equal(server.receipt.Deadline) ||
		!slices.Equal(record.Receipt.Command, server.receipt.Command) ||
		record.Receipt.LLMProfile != server.receipt.LLMProfile {
		t.Fatalf("receipt on disk: %+v, %v", record.Receipt, err)
	}

	if report := workerReport(t, loop, sender); !report.Complete || len(report.Starts) != 1 ||
		report.Starts[0].ID != "one" || report.Starts[0].Phase != workloads.PhaseRunning {
		t.Fatalf("report with two offers and one slot: %+v", report)
	}

	// The supervisor recorded the workload's loss as the worker went away.
	record.Folder.Held, record.Folder.Gone = false, true

	err = writeWorkerRecords(record)
	if err != nil {
		t.Fatal(err)
	}

	// A recovered boot marker alone forbids a second boot, even before the
	// worker knows the time that the supervisor stopped.
	loop.boot(t.Context(), &sender, record.Folder)
	loop.work.wait()
	if disk.boots != 1 {
		t.Fatalf("booted again from a stored marker: %d boots", disk.boots)
	}

	record.Folder.FinishedAt = time.Now()
	err = writeWorkerRecords(record)
	if err != nil {
		t.Fatal(err)
	}

	sender.Run++
	recovered := new(workerDisk)
	recovered.dir = dir
	loop = workerLoop(recovered, server)
	server.offer.Reserved = nil
	server.offer.Stops = []workloads.Stop{{StartID: "one", Reservation: 7, Number: 14, Reason: "", Grace: 0, Unknown: false}}
	server.offer.Control = 14

	report := workerReport(t, loop, sender)
	if !report.Complete || len(report.Starts) != 1 || report.Starts[0].ID != "one" {
		t.Fatalf("recovery report omitted the claim: %+v", report)
	}

	workerPass(t, loop, &sender)

	result := server.ended.Result
	if recovered.boots != 0 || recovered.causes != 0 || server.ended.Run != sender.Run ||
		result.Reason != workloads.LostReason || result.ExitCode != nil ||
		!result.FinishedAt.Equal(record.Folder.FinishedAt) {
		t.Fatalf("recovered boots %d, causes %d, end %+v", recovered.boots, recovered.causes, server.ended)
	}

	t.Logf("claim retried with reservation %d, booted once with %q, recovery reported %s with no exit code",
		claim.Reservation, record.Receipt.Command, result.Reason)
}

func TestWorkerHoldsBootUntilStopIsStored(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	server, disk := new(workerServer), new(workerDisk)
	server.dir, disk.dir, disk.causeError = dir, dir, errWorkerFixture
	claim := loopClaim()

	var record workerRecords

	record.Folder.Dir = filepath.Join(dir, claim.StartID)
	record.Folder.StartID, record.Folder.Reservation = claim.StartID, claim.Reservation
	record.Folder.Claimed, record.Folder.Unbooted, record.Folder.Gone = true, true, true
	record.Receipt.Command = []string{"true"}

	err := writeWorkerRecords(record)
	if err != nil {
		t.Fatal(err)
	}

	server.offer.Control = 18
	server.offer.Stops = []workloads.Stop{
		{StartID: claim.StartID, Reservation: claim.Reservation, Number: 18, Reason: "", Grace: time.Second, Unknown: false},
	}

	loop := workerLoop(disk, server)
	report := workerReport(t, loop, claim)
	workerPass(t, loop, &claim)

	if report.Control != nil || disk.boots != 0 || disk.causes != 1 {
		t.Fatalf("control %v, boots %d, stop writes %d", report.Control, disk.boots, disk.causes)
	}

	disk.causeError = nil

	report = workerReport(t, loop, claim)
	workerPass(t, loop, &claim)

	if report.Control == nil || *report.Control != server.offer.Control ||
		disk.boots != 0 || server.ended.Result.Reason != workloads.StoppedReason {
		t.Fatalf("control %v, boots %d, end %+v", report.Control, disk.boots, server.ended)
	}
}

func TestWorkerEnforcesDeadline(t *testing.T) {
	t.Parallel()

	server, disk := new(workerServer), new(workerDisk)
	server.dir = t.TempDir()
	disk.dir = server.dir
	claim := loopClaim()
	loop := workerLoop(disk, server)

	var record workerRecords

	record.Folder.Dir = filepath.Join(disk.dir, claim.StartID)
	record.Folder.StartID, record.Folder.Reservation = claim.StartID, claim.Reservation
	record.Folder.Claimed, record.Folder.Held, record.Folder.Marker = true, true, true
	record.Folder.Deadline = time.Now().Add(-time.Second)

	err := writeWorkerRecords(record)
	if err != nil {
		t.Fatal(err)
	}

	for range 3 {
		workerPass(t, loop, &claim)
	}

	if disk.causes != 1 || disk.stops != 1 || server.ended.Result.Reason != workloads.DeadlineReason {
		t.Fatalf("stop writes %d, stops %d, end %+v", disk.causes, disk.stops, server.ended)
	}
}

type pausedIntent struct {
	disk    *workerDisk
	started chan struct{}
	unblock chan struct{}
}

func (p pausedIntent) Intend(ctx context.Context, intent workloads.Intent) error {
	close(p.started)
	<-p.unblock

	return p.disk.Intend(ctx, intent)
}

func TestGateSerializesDiskIntentAndLaunch(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()

	synctest.Test(t, func(t *testing.T) {
		disk := new(workerDisk)
		disk.dir = dir
		paused := pausedIntent{disk: disk, started: make(chan struct{}), unblock: make(chan struct{})}
		loop := workerLoop(disk, new(workerServer))
		gate, ctx := loop.Gate, t.Context()
		var intent workloads.Intent

		intent.Claim = loopClaim()

		err := gate.Acquire(ctx)
		if err != nil {
			t.Fatal(err)
		}

		reserved := make(chan error, 1)

		go func() { reserved <- gate.Reserve(ctx, paused, intent) }()

		<-paused.started

		taking, cancel := context.WithCancel(ctx)
		defer cancel()

		launch := make(chan error, 1)

		go func() { launch <- gate.Take(taking) }()

		locked := !gate.taking.TryLock()
		if !locked {
			gate.taking.Unlock()
			t.Error("the intent was written outside the gate")
		}

		close(paused.unblock)

		err = <-reserved
		if err != nil {
			t.Fatal(err)
		}

		synctest.Wait()

		if len(launch) != 0 {
			t.Error("the launch entered while the start held the slot")
		}

		cancel()

		err = <-launch
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("competing launch: %v", err)
		}

		gate.Release()
	})
}

func TestWorkerRefusesFailedPreparation(t *testing.T) {
	t.Parallel()

	server, disk := new(workerServer), new(workerDisk)
	disk.dir = t.TempDir()
	disk.prepareError = workloads.PreparationError{Reason: workloads.ImageReason, Cause: errWorkerFixture}
	claim := loopClaim()
	server.offer.Reserved = []workloads.Offer{{StartID: claim.StartID, Reservation: claim.Reservation, Number: 9}}
	server.offer.Control = 9
	loop := workerLoop(disk, server)

	workerReport(t, loop, claim)
	workerPass(t, loop, &claim)

	if server.refusal.Claim != claim || server.refusal.Reason != workloads.ImageReason ||
		len(disk.Scan(t.Context()).Starts) != 0 || len(server.claims) != 0 {
		t.Fatalf("refusal %+v, claims %v", server.refusal, server.claims)
	}
}
