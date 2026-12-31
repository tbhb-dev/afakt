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

// situation is an instance of the worker w with reservation 3, whose latest run is 2,
// and a message about it from that worker.
type situation struct {
	instance domain.InstanceRecord
	worker   domain.WorkerRow
	claim    workloads.Claim
}

func held(state workloads.InstanceState) situation {
	var instance domain.InstanceRecord

	instance.State, instance.WorkerID, instance.Reservation = state, "w", 3

	if state == workloads.InstanceClaimed || state == workloads.InstanceEnded {
		instance.ClaimedAt, instance.ClaimRun = time.Unix(1, 0), 2
	}

	var worker domain.WorkerRow

	worker.ID, worker.Run = "w", 2

	return situation{
		instance: instance,
		worker:   worker,
		claim:    workloads.Claim{InstanceID: "s", WorkerID: "w", Run: 2, Reservation: 3},
	}
}

func messages() []domain.Message {
	return []domain.Message{
		domain.ClaimMessage, domain.RefusalMessage, domain.ResultMessage,
		domain.OutputMessage, domain.CredentialsMessage, domain.PreparationMessage,
		domain.InputMessage,
	}
}

// standings are what each message of messages() gets, in their order.
type standings [7]domain.Standing

const (
	refused = domain.NotHeld
	holds   = domain.Holds
	repeats = domain.Repeats
)

type holdCase struct {
	state  workloads.InstanceState
	change func(*situation)
	want   standings
}

func checkHold(t *testing.T, cases map[string]holdCase) {
	t.Helper()

	for name, test := range cases {
		for index, message := range messages() {
			given := held(test.state)
			if test.change != nil {
				test.change(&given)
			}

			got := domain.Hold(message, given.instance, given.worker, given.claim)
			if got != test.want[index] {
				t.Errorf("%s, message %d: got %d, want %d", name, message, got, test.want[index])
			}
		}
	}
}

// Each row is one of the places where the messages differ.
func TestHoldByState(t *testing.T) {
	t.Parallel()

	checkHold(t, map[string]holdCase{
		"reserved": {
			workloads.InstanceReserved,
			nil,
			standings{holds, holds, refused, refused, refused, holds, refused},
		},
		"claimed": {
			workloads.InstanceClaimed,
			nil,
			standings{repeats, refused, holds, holds, holds, holds, holds},
		},
		// An output part needs a claim. An instance that ended without one takes none.
		"ended after a claim": {
			workloads.InstanceEnded,
			nil,
			standings{repeats, repeats, repeats, repeats, refused, refused, refused},
		},
		"ended without a claim": {
			workloads.InstanceEnded, func(s *situation) { s.instance.ClaimedAt = time.Time{} },
			standings{repeats, repeats, repeats, refused, refused, refused, refused},
		},
		// Only a refusal counts a withdrawn reservation as done.
		"withdrawn": {
			workloads.InstanceWithdrawn,
			nil,
			standings{refused, repeats, refused, refused, refused, refused, refused},
		},
		"waiting": {
			workloads.InstanceWaiting,
			nil,
			standings{refused, refused, refused, refused, refused, refused, refused},
		},
	})

	given := held(workloads.InstanceClaimed)

	got := domain.Hold(domain.Message(99), given.instance, given.worker, given.claim)
	if got != domain.NotHeld {
		t.Errorf("an unknown message got %d", got)
	}
}

// What a stop, another sender and another run change.
func TestHoldBySender(t *testing.T) {
	t.Parallel()

	checkHold(t, map[string]holdCase{
		// A stop ends what a claim of a reserved instance, credentials and preparation get.
		"reserved with a stop": {
			workloads.InstanceReserved,
			func(s *situation) { s.instance.StopRequestedAt = time.Unix(2, 0) },
			standings{refused, holds, refused, refused, refused, refused, refused},
		},
		"claimed with a stop": {
			workloads.InstanceClaimed,
			func(s *situation) { s.instance.StopRequestedAt = time.Unix(2, 0) },
			standings{repeats, refused, holds, holds, refused, refused, refused},
		},
		"reserved, another worker": {
			workloads.InstanceReserved, func(s *situation) { s.claim.WorkerID = "x" },
			standings{refused, refused, refused, refused, refused, refused, refused},
		},
		// A claim alone gets the end of an instance that it doesn't hold.
		"ended, another worker": {
			workloads.InstanceEnded, func(s *situation) { s.claim.WorkerID = "x" },
			standings{repeats, refused, refused, refused, refused, refused, refused},
		},
		"ended, another reservation": {
			workloads.InstanceEnded, func(s *situation) { s.claim.Reservation = 4 },
			standings{repeats, refused, refused, refused, refused, refused, refused},
		},
		// A claim alone takes a run that's newer than the saved one for the end.
		"ended, an unsaved run": {
			workloads.InstanceEnded, func(s *situation) { s.claim.Run = 3 },
			standings{repeats, refused, refused, refused, refused, refused, refused},
		},
		"ended, an older run": {
			workloads.InstanceEnded, func(s *situation) { s.claim.Run = 1 },
			standings{refused, refused, refused, refused, refused, refused, refused},
		},
		"claimed, an unsaved run": {
			workloads.InstanceClaimed, func(s *situation) { s.claim.Run = 3 },
			standings{refused, refused, refused, refused, refused, refused, refused},
		},
	})
}

// What the run of the claim and a removal of the worker change.
func TestHoldByRun(t *testing.T) {
	t.Parallel()

	checkHold(t, map[string]holdCase{
		// An earlier run's claim gets its receipt and its credentials in the next run.
		"claimed by the run before": {
			workloads.InstanceClaimed, func(s *situation) { s.instance.ClaimRun = 1 },
			standings{repeats, refused, holds, holds, holds, holds, holds},
		},
		"claimed by a later run": {
			workloads.InstanceClaimed, func(s *situation) { s.instance.ClaimRun = 3 },
			standings{refused, refused, holds, holds, refused, holds, holds},
		},
		// A removed worker only learns what stands, but no output of it.
		"removed, reserved": {
			workloads.InstanceReserved, func(s *situation) { s.worker.Removed = true },
			standings{refused, refused, refused, refused, refused, refused, refused},
		},
		"removed, claimed": {
			workloads.InstanceClaimed, func(s *situation) { s.worker.Removed = true },
			standings{refused, refused, refused, refused, refused, refused, refused},
		},
		"removed, ended": {
			workloads.InstanceEnded, func(s *situation) { s.worker.Removed = true },
			standings{repeats, repeats, repeats, refused, refused, refused, refused},
		},
	})
}

// Safety: no message but a claim gets anything for an instance from a sender that
// the instance doesn't name, or from a run that isn't the latest one.
func TestHoldNeedsTheHolder(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		states := []workloads.InstanceState{
			workloads.InstanceReserved,
			workloads.InstanceClaimed,
			workloads.InstanceWithdrawn,
			workloads.InstanceEnded,
		}
		given := held(rapid.SampledFrom(states).Draw(run, "state"))
		given.claim.WorkerID = rapid.SampledFrom([]string{"w", "x"}).Draw(run, "worker")
		given.claim.Run = rapid.Int64Range(1, 3).Draw(run, "run")
		given.claim.Reservation = rapid.Int64Range(2, 4).Draw(run, "reservation")
		given.worker.Removed = rapid.Bool().Draw(run, "removed")
		message := rapid.SampledFrom(messages()).Draw(run, "message")

		holds := given.claim.WorkerID == "w" && given.claim.Run == 2 && given.claim.Reservation == 3
		got := domain.Hold(message, given.instance, given.worker, given.claim)
		disposition := message == domain.ClaimMessage &&
			given.instance.State == workloads.InstanceEnded

		if !holds && got != domain.NotHeld && !disposition {
			run.Fatalf("%+v got %d for message %d", given.claim, got, message)
		}

		if given.worker.Removed && got == domain.Holds {
			run.Fatalf("a removed worker holds for message %d", message)
		}
	})
}
