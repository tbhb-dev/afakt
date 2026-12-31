// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package domain

import "go.tbhb.dev/afakt/internal/modules/workloads"

// Message is what a worker says or asks about a start.
type Message int

// The messages whose sender has to hold the start.
const (
	ClaimMessage Message = iota
	RefusalMessage
	// ResultMessage is an outcome or a confirmed end.
	ResultMessage
	OutputMessage
	CredentialsMessage
	PreparationMessage
	InputMessage
)

// Standing says what the sender of a message can do with its start.
type Standing int

const (
	// NotHeld refuses the message.
	NotHeld Standing = iota
	// Holds lets the message act on the start.
	Holds
	// Repeats answers with what stands. The message changes nothing.
	Repeats
)

// Hold is the one answer to whether the sender of a message holds a start.
// worker is the row of the worker that the claim names. A sender without a row
// counts as a removed one, except for a claim, a refusal and a result, which
// need the row.
//
// A sender holds a start that names its worker and its reservation, in the run of
// the worker's latest report. The messages differ in what else they need:
//
//   - A claim also gets the end of a start that it doesn't hold, unless its run is
//     older than the latest one.
//   - A refusal, a result and a claim get their answer again after the start has
//     moved on, also from a removed worker. So does a part of the output that's
//     stored, but not from a removed worker.
//   - Credentials require the same worker run that committed the claim.
//   - A stop ends what a claim, credentials and the preparation get.
func Hold(
	message Message, start StartRecord, worker WorkerRow, claim workloads.Claim,
) Standing {
	named := start.WorkerID == claim.WorkerID && start.Reservation == claim.Reservation

	if message == ClaimMessage {
		return holdForClaim(start, worker, claim, named)
	}

	if !named || worker.Run != claim.Run {
		return NotHeld
	}

	return holdNamed(message, start, worker.Removed, claim.Run)
}

func holdNamed(message Message, start StartRecord, removed bool, run int64) Standing {
	if message == RefusalMessage {
		return holdForRefusal(start, removed)
	}

	if message == ResultMessage {
		return holdForResult(start, removed)
	}

	if message == OutputMessage {
		return holdForOutput(start, removed)
	}

	if message == CredentialsMessage || message == PreparationMessage || message == InputMessage {
		return holdForWork(message, start, removed, run)
	}

	return NotHeld
}

func holdForRefusal(start StartRecord, removed bool) Standing {
	done := start.State == workloads.StartEnded || start.State == workloads.StartWithdrawn

	return standing(start.State == workloads.StartReserved && !removed, done)
}

func holdForResult(start StartRecord, removed bool) Standing {
	return standing(start.State == workloads.StartClaimed && !removed,
		start.State == workloads.StartEnded)
}

// An output part needs a claim, also for a repetition.
func holdForOutput(start StartRecord, removed bool) Standing {
	sent := !removed && !start.ClaimedAt.IsZero()

	return standing(sent && start.State == workloads.StartClaimed, sent)
}

// holdForWork authorizes preparation before or after a claim, and credentials
// and the input only after a claim. A stop ends all three. A worker that has
// started again reads the input of its claim again, but gets no credentials.
func holdForWork(message Message, start StartRecord, removed bool, run int64) Standing {
	authorizedRun := message != CredentialsMessage || start.ClaimRun == run
	open := start.State == workloads.StartClaimed ||
		message == PreparationMessage && start.State == workloads.StartReserved

	return standing(authorizedRun && open && start.StopRequestedAt.IsZero() && !removed, false)
}

// standing holds a start that the message can act on, and otherwise repeats the
// answer to one that the message may come for again.
func standing(holds, repeats bool) Standing {
	switch {
	case holds:
		return Holds
	case repeats:
		return Repeats
	default:
		return NotHeld
	}
}

// A run gets a receipt only once it has registered. Until then, the run before it
// may still have the same one. The receipt comes before any look at a stop,
// because a lost answer would leave a start that nobody ends.
func holdForClaim(start StartRecord, worker WorkerRow, claim workloads.Claim, named bool) Standing {
	switch {
	case claim.Run < worker.Run:
		return NotHeld
	case start.State == workloads.StartEnded:
		return Repeats
	case worker.Removed || !named || claim.Run != worker.Run:
		return NotHeld
	case start.State == workloads.StartClaimed && start.ClaimRun <= claim.Run:
		return Repeats
	default:
		return standing(
			start.State == workloads.StartReserved && start.StopRequestedAt.IsZero(),
			false,
		)
	}
}
