// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package domain_test

import (
	"testing"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
)

// situation is a start of the worker w with reservation 3, whose latest run is 2,
// and a message about it from that worker.
type situation struct {
	start  domain.StartRecord
	worker domain.WorkerRow
	claim  workloads.Claim
}

func held(state workloads.StartState) situation {
	var start domain.StartRecord

	start.State, start.WorkerID, start.Reservation = state, "w", 3

	if state == workloads.StartClaimed || state == workloads.StartEnded {
		start.ClaimedAt, start.ClaimRun = time.Unix(1, 0), 2
	}

	return situation{
		start:  start,
		worker: domain.WorkerRow{ID: "w", Run: 2},
		claim:  workloads.Claim{StartID: "s", WorkerID: "w", Run: 2, Reservation: 3},
	}
}

func messages() []domain.Message {
	return []domain.Message{
		domain.ClaimMessage, domain.RefusalMessage, domain.ResultMessage,
		domain.OutputMessage, domain.InputMessage, domain.PreparationMessage,
	}
}

// standings are what each message of messages() gets, in their order.
type standings [6]domain.Standing

const (
	no     = domain.NotHeld
	yes    = domain.Holds
	repeat = domain.Repeats
)

// Each row is one of the places where the messages differ.
func TestHold(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		state  workloads.StartState
		change func(*situation)
		want   standings
	}{
		"reserved": {workloads.StartReserved, nil, standings{yes, yes, no, no, no, yes}},
		"claimed":  {workloads.StartClaimed, nil, standings{repeat, no, yes, yes, yes, yes}},
		// An output part needs a claim. A start that ended without one takes none.
		"ended after a claim": {
			workloads.StartEnded, nil, standings{repeat, repeat, repeat, repeat, no, no},
		},
		"ended without a claim": {
			workloads.StartEnded, func(s *situation) { s.start.ClaimedAt = time.Time{} },
			standings{repeat, repeat, repeat, no, no, no},
		},
		// Only a refusal counts a withdrawn reservation as done.
		"withdrawn": {workloads.StartWithdrawn, nil, standings{no, repeat, no, no, no, no}},
		"waiting":   {workloads.StartWaiting, nil, standings{no, no, no, no, no, no}},
		// A stop ends what a claim of a reserved start, the input and the preparation get.
		"reserved with a stop": {
			workloads.StartReserved, func(s *situation) { s.start.StopRequestedAt = time.Unix(2, 0) },
			standings{no, yes, no, no, no, no},
		},
		"claimed with a stop": {
			workloads.StartClaimed, func(s *situation) { s.start.StopRequestedAt = time.Unix(2, 0) },
			standings{repeat, no, yes, yes, no, no},
		},
		// A claim alone gets the end of a start that it doesn't hold.
		"ended, another worker": {
			workloads.StartEnded, func(s *situation) { s.claim.WorkerID = "x" },
			standings{repeat, no, no, no, no, no},
		},
		"ended, another reservation": {
			workloads.StartEnded, func(s *situation) { s.claim.Reservation = 4 },
			standings{repeat, no, no, no, no, no},
		},
		// A claim alone takes a run that's newer than the saved one for the end.
		"ended, an unsaved run": {
			workloads.StartEnded, func(s *situation) { s.claim.Run = 3 },
			standings{repeat, no, no, no, no, no},
		},
		"ended, an older run": {
			workloads.StartEnded, func(s *situation) { s.claim.Run = 1 },
			standings{no, no, no, no, no, no},
		},
		"claimed, an unsaved run": {
			workloads.StartClaimed, func(s *situation) { s.claim.Run = 3 },
			standings{no, no, no, no, no, no},
		},
		// An earlier run's claim gets its receipt in the next run.
		"claimed by the run before": {
			workloads.StartClaimed, func(s *situation) { s.start.ClaimRun = 1 },
			standings{repeat, no, yes, yes, yes, yes},
		},
		"claimed by a later run": {
			workloads.StartClaimed, func(s *situation) { s.start.ClaimRun = 3 },
			standings{no, no, yes, yes, yes, yes},
		},
		// A removed worker only learns what stands, but no output of it.
		"removed, reserved": {
			workloads.StartReserved, func(s *situation) { s.worker.Removed = true },
			standings{no, no, no, no, no, no},
		},
		"removed, ended": {
			workloads.StartEnded, func(s *situation) { s.worker.Removed = true },
			standings{repeat, repeat, repeat, no, no, no},
		},
	} {
		for i, message := range messages() {
			at := held(test.state)
			if test.change != nil {
				test.change(&at)
			}

			if got := domain.Hold(message, at.start, at.worker, at.claim); got != test.want[i] {
				t.Errorf("%s, message %d: got %d, want %d", name, message, got, test.want[i])
			}
		}
	}

	if got := domain.Hold(domain.Message(99), held(workloads.StartClaimed).start,
		domain.WorkerRow{Run: 2}, held(workloads.StartClaimed).claim); got != domain.NotHeld {
		t.Errorf("an unknown message got %d", got)
	}
}

// Safety: no message but a claim gets anything for a start from a sender that
// the start doesn't name, or from a run that isn't the latest one.
func TestHoldNeedsTheHolder(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		states := []workloads.StartState{
			workloads.StartReserved, workloads.StartClaimed, workloads.StartWithdrawn, workloads.StartEnded,
		}
		at := held(rapid.SampledFrom(states).Draw(run, "state"))
		at.claim.WorkerID = rapid.SampledFrom([]string{"w", "x"}).Draw(run, "worker")
		at.claim.Run = rapid.Int64Range(1, 3).Draw(run, "run")
		at.claim.Reservation = rapid.Int64Range(2, 4).Draw(run, "reservation")
		at.worker.Removed = rapid.Bool().Draw(run, "removed")
		message := rapid.SampledFrom(messages()).Draw(run, "message")

		holds := at.claim.WorkerID == "w" && at.claim.Run == 2 && at.claim.Reservation == 3
		got := domain.Hold(message, at.start, at.worker, at.claim)
		disposition := message == domain.ClaimMessage && at.start.State == workloads.StartEnded

		if !holds && got != domain.NotHeld && !disposition {
			run.Fatalf("%+v got %d for message %d", at.claim, got, message)
		}

		if at.worker.Removed && got == domain.Holds {
			run.Fatalf("a removed worker holds for message %d", message)
		}
	})
}
