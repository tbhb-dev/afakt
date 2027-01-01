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

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
)

func TestWorkerClaimAndRecover(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	now := time.Now()
	server, disk := new(workerServer), new(workerDisk)
	server.dir, disk.dir = dir, dir
	server.offer.Reserved = []workloads.Offer{
		{InstanceID: loopInstanceID, Reservation: 7, Number: 12},
		{InstanceID: "two", Reservation: 4, Number: 13},
	}
	server.offer.Control = 13
	server.receipt.Command, server.receipt.LLMProfile = []string{
		"printf",
		"worker ready",
	}, "provider:profile"
	server.receipt.Deadline = now.Add(time.Hour)

	sender := loopClaim()
	loop := workerLoop(disk, server)
	workerReport(t, loop, sender)

	checkIntentInFlight(t, disk, loop, sender)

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

	record, err := readWorkerRecords(filepath.Join(dir, loopInstanceID))
	if err != nil || !record.Receipt.Deadline.Equal(server.receipt.Deadline) ||
		!slices.Equal(record.Receipt.Command, server.receipt.Command) ||
		record.Receipt.LLMProfile != server.receipt.LLMProfile {
		t.Fatalf("receipt on disk: %+v, %v", record.Receipt, err)
	}

	checkCompleteInstance(t, workerReport(t, loop, sender), workloads.PhaseRunning)

	checkRecoveredLoss(t, disk, server, loop, sender, record)
}

func checkIntentInFlight(t *testing.T, disk *workerDisk, loop *delivery, sender workloads.Claim) {
	t.Helper()

	// A published folder can be visible before its writer has finished.
	published, committed := make(chan struct{}), make(chan struct{})
	disk.intentWritten = func() { close(published); <-committed }

	loop.pass(t.Context(), &sender)
	<-published
	loop.pass(t.Context(), &sender)

	loop.work.mu.Lock()
	_, claimedEarly := loop.work.entries["claim "+filepath.Join(disk.dir, loopInstanceID)]
	loop.work.mu.Unlock()
	close(committed)
	loop.work.wait()

	if claimedEarly {
		t.Fatal("a claim was scheduled before the intent write returned")
	}
}

func checkRecoveredLoss(
	t *testing.T, disk *workerDisk, server *workerServer, loop *delivery,
	sender workloads.Claim, record workerRecords,
) {
	t.Helper()

	// The supervisor recorded the workload's loss as the worker went away.
	record.Folder.Held, record.Folder.Gone = false, true

	saveWorkerRecords(t, record)

	// A recovered boot marker alone forbids a second boot, even before the
	// worker knows the time that the supervisor stopped.
	loop.boot(t.Context(), &sender, record.Folder)
	loop.work.wait()

	if disk.boots != 1 {
		t.Fatalf("booted again from a stored marker: %d boots", disk.boots)
	}

	record.Folder.FinishedAt = time.Now()

	saveWorkerRecords(t, record)

	sender.Run++
	recovered := new(workerDisk)
	recovered.dir = disk.dir
	loop = workerLoop(recovered, server)
	server.offer.Reserved = nil
	server.offer.Stops = []workloads.Stop{
		{
			InstanceID: loopInstanceID, Reservation: 7, Number: 14,
			Reason: "", Grace: 0, Unknown: false,
		},
	}
	server.offer.Control = 14

	checkCompleteInstance(t, workerReport(t, loop, sender), workloads.PhaseEnding)

	if recovered.causes != 0 {
		t.Fatal("the worker stored a stop for an already recorded end")
	}

	loop = restartWithLateCause(t, record, recovered, server, &sender)

	workerPass(t, loop, &sender)

	result := server.ended.Result
	if recovered.boots != 0 || server.ended.Run != sender.Run ||
		result.Reason != workloads.LostReason || result.ExitCode != nil ||
		!result.FinishedAt.Equal(record.Folder.FinishedAt) {
		t.Fatalf("recovered boots %d, causes %d, end %+v",
			recovered.boots, recovered.causes, server.ended)
	}

	t.Logf(
		"claim retried with reservation %d, booted once with %q, recovery reported %s with no exit code",
		sender.Reservation,
		record.Receipt.Command,
		result.Reason,
	)
}

func restartWithLateCause(
	t *testing.T,
	record workerRecords,
	recovered *workerDisk,
	server *workerServer,
	sender *workloads.Claim,
) *delivery {
	t.Helper()

	// A stop writer could have read the folder before the supervisor recorded
	// the loss. The cause on disk still comes after the finish time.
	record.Folder.Cause = &workloads.Cause{
		Reason: workloads.StoppedReason, At: record.Folder.FinishedAt.Add(time.Second), Grace: 0,
	}
	saveWorkerRecords(t, record)

	sender.Run++
	loop := workerLoop(recovered, server)
	checkCompleteInstance(t, workerReport(t, loop, *sender), workloads.PhaseEnding)

	return loop
}

func checkCompleteInstance(t *testing.T, report workloads.Report, phase workloads.Phase) {
	t.Helper()

	if !report.Complete || len(report.Instances) != 1 ||
		report.Instances[0].ID != loopInstanceID || report.Instances[0].Phase != phase {
		t.Fatalf("complete report for phase %s: %+v", phase, report)
	}
}

// Safety: a recovered marker without a start time is ambiguous even if a stop
// was recorded. A folder known to have ended before the marker is NotStarted.
func TestWorkerRecoversMarkerWithoutStart(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		claim := loopClaim()
		claim.Run++

		disk, server := new(workerDisk), new(workerServer)
		disk.dir = t.TempDir()

		var record workerRecords

		instance := &record.Folder
		instance.Dir = filepath.Join(disk.dir, claim.InstanceID)
		instance.InstanceID, instance.Reservation = claim.InstanceID, claim.Reservation
		instance.Claimed, instance.Gone = true, true
		instance.Marker = rapid.Bool().Draw(run, "marker survived")

		want := workloads.NotStartedReason
		if instance.Marker {
			want = workloads.LostReason

			if rapid.Bool().Draw(run, "stop was recorded") {
				instance.Cause = &workloads.Cause{
					Reason: workloads.StoppedReason,
					At:     time.Now(),
					Grace:  0,
				}
			}
		}

		saveWorkerRecords(t, record)

		loop := workerLoop(disk, server)
		checkCompleteInstance(t, workerReport(t, loop, claim), workloads.PhaseEnding)
		workerPass(t, loop, &claim)

		end := server.ended
		if end.Run != claim.Run || end.CreationMarker != instance.Marker || disk.boots != 0 {
			run.Fatalf("recovered end %+v after %d boots", end, disk.boots)
		}

		result := end.Result
		if result.Reason != want || result.ExitCode != nil || !result.StartedAt.IsZero() {
			run.Fatalf("recovered result %+v, want reason %s", result, want)
		}
	})
}

func TestWorkerHoldsBootUntilStopIsStored(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	server, disk := new(workerServer), new(workerDisk)
	server.dir, disk.dir, disk.causeError = dir, dir, errWorkerFixture
	claim := loopClaim()

	var record workerRecords

	record.Folder.Dir = filepath.Join(dir, claim.InstanceID)
	record.Folder.InstanceID, record.Folder.Reservation = claim.InstanceID, claim.Reservation
	record.Folder.Claimed, record.Folder.Unbooted, record.Folder.Gone = true, true, true
	record.Receipt.Command = []string{startCommand}

	err := writeWorkerRecords(record)
	if err != nil {
		t.Fatal(err)
	}

	server.offer.Control = 18
	server.offer.Stops = []workloads.Stop{
		{
			InstanceID:  claim.InstanceID,
			Reservation: claim.Reservation,
			Number:      18,
			Reason:      "",
			Grace:       time.Second,
			Unknown:     false,
		},
	}

	loop := workerLoop(disk, server)

	var report workloads.Report

	report.ID, report.Run = claim.WorkerID, claim.Run

	_, err = loop.attempt(t.Context(), loop.log, &report, nil)
	if !errors.Is(err, errWorkerFixture) {
		t.Fatalf("stop write error: %v", err)
	}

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

	record.Folder.Dir = filepath.Join(disk.dir, claim.InstanceID)
	record.Folder.InstanceID, record.Folder.Reservation = claim.InstanceID, claim.Reservation
	record.Folder.Claimed, record.Folder.Held, record.Folder.Marker = true, true, true
	record.Folder.Deadline = time.Now().Add(-time.Second)

	err := writeWorkerRecords(record)
	if err != nil {
		t.Fatal(err)
	}

	for range 3 {
		workerPass(t, loop, &claim)
	}

	if disk.causes != 1 || disk.stops != 1 ||
		server.ended.Result.Reason != workloads.DeadlineReason {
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
		paused := pausedIntent{
			disk:    disk,
			started: make(chan struct{}),
			unblock: make(chan struct{}),
		}
		gate, ctx := workerLoop(disk, new(workerServer)).Gate, t.Context()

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

	// Their words go to the person.
	for _, cause := range []workloads.Error{workloads.ErrNoScope, workloads.ErrNoBreakaway} {
		server, disk := new(workerServer), new(workerDisk)
		disk.dir = t.TempDir()
		disk.prepareError = workloads.PreparationError{
			Reason: domain.PreparationFailed,
			Cause:  cause,
		}
		claim := loopClaim()
		server.offer.Reserved = []workloads.Offer{
			{InstanceID: claim.InstanceID, Reservation: claim.Reservation, Number: 9},
		}
		server.offer.Control = 9
		loop := workerLoop(disk, server)

		workerReport(t, loop, claim)
		workerPass(t, loop, &claim)

		if server.refusal.Claim != claim || server.refusal.Reason != domain.PreparationFailed ||
			server.refusal.Message != cause.Error() ||
			len(disk.Scan(t.Context()).Instances) != 0 || len(server.claims) != 0 {
			t.Fatalf("refusal %+v, claims %v", server.refusal, server.claims)
		}
	}
}

// Liveness: the worker's words about an image that it couldn't get go to the server, and
// only those, because the cause can name anything. The image comes from the server of the
// instance's claim.
func TestWorkerSaysWhyAnImageIsMissing(t *testing.T) {
	t.Parallel()

	server, disk := new(workerServer), new(workerDisk)
	disk.dir = t.TempDir()
	disk.prepareError = workloads.PreparationError{
		Reason: domain.ImageAccessMissing,
		Cause: errors.Join(&workloads.ImageError{
			Kind: workloads.ErrNoImageToken, Reason: "no token\nhere",
		}, errWorkerFixture),
	}
	claim := loopClaim()
	server.offer.Reserved = []workloads.Offer{
		{InstanceID: claim.InstanceID, Reservation: claim.Reservation, Number: 9},
	}
	server.offer.Control = 9
	loop := workerLoop(disk, server)

	workerReport(t, loop, claim)
	workerPass(t, loop, &claim)

	if server.refusal.Reason != domain.ImageAccessMissing ||
		server.refusal.Message != "no token here" {
		t.Fatalf("refusal %+v", server.refusal)
	}

	image := claimImage{server, claim}

	pull, err := image.Pull(t.Context(), "amd64")
	_, openErr := image.Open(t.Context(), "sha256:x")

	if err != nil || !pull.Done || !errors.Is(openErr, errors.ErrUnsupported) {
		t.Fatalf("image of the claim: %+v, %v, %v", pull, err, openErr)
	}
}

// Why a worker refuses an image goes to the server in afakt's own words.
func TestWorkerSaysWhyItRefusesAnImage(t *testing.T) {
	t.Parallel()

	server, disk := new(workerServer), new(workerDisk)
	disk.dir = t.TempDir()
	disk.prepareError = workloads.PreparationError{
		Reason: domain.ImageInvalid,
		Cause: &workloads.ImageError{
			Kind:   workloads.ErrUnsupported,
			Reason: "the image's USER is 101",
		},
	}
	claim := loopClaim()
	server.offer.Reserved = []workloads.Offer{
		{InstanceID: claim.InstanceID, Reservation: claim.Reservation, Number: 9},
	}
	server.offer.Control = 9
	loop := workerLoop(disk, server)

	workerReport(t, loop, claim)
	workerPass(t, loop, &claim)

	if server.refusal.Message != "the image's USER is 101" {
		t.Fatalf("got the refusal %+v", server.refusal)
	}
}
