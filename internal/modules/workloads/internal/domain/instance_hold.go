// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package domain

import "go.tbhb.dev/afakt/internal/modules/workloads"

// Message is what a worker says or asks about an instance.
type Message int

// The messages whose sender has to hold the instance.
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

// Standing says what the sender of a message can do with its instance.
type Standing int

const (
	// NotHeld refuses the message.
	NotHeld Standing = iota
	// Holds lets the message act on the instance.
	Holds
	// Repeats answers with what stands. The message changes nothing.
	Repeats
)

// Hold is the one answer to whether the sender of a message holds an instance.
// worker is the row of the worker that the claim names. A sender without a row
// counts as a removed one, except for a claim, a refusal and a result, which
// need the row.
//
// A sender holds an instance that names its worker and its reservation, in the run of
// the worker's latest report. The messages differ in what else they need:
//
//   - A claim also gets the end of an instance that it doesn't hold, unless its run is
//     older than the latest one.
//   - A refusal, a result and a claim get their answer again after the instance has
//     moved on, also from a removed worker. So does a part of the output that's
//     stored, but not from a removed worker.
//   - Credentials require the same worker run that committed the claim.
//   - A stop ends what a claim, credentials and the preparation get.
func Hold(
	message Message, instance InstanceRecord, worker WorkerRow, claim workloads.Claim,
) Standing {
	named := instance.WorkerID == claim.WorkerID && instance.Reservation == claim.Reservation

	if message == ClaimMessage {
		return holdForClaim(instance, worker, claim, named)
	}

	if !named || worker.Run != claim.Run {
		return NotHeld
	}

	return holdNamed(message, instance, worker.Removed, claim.Run)
}

func holdNamed(message Message, instance InstanceRecord, removed bool, run int64) Standing {
	if message == RefusalMessage {
		return holdForRefusal(instance, removed)
	}

	if message == ResultMessage {
		return holdForResult(instance, removed)
	}

	if message == OutputMessage {
		return holdForOutput(instance, removed)
	}

	if message == CredentialsMessage || message == PreparationMessage || message == InputMessage {
		return holdForWork(message, instance, removed, run)
	}

	return NotHeld
}

func holdForRefusal(instance InstanceRecord, removed bool) Standing {
	done := instance.State == workloads.InstanceEnded ||
		instance.State == workloads.InstanceWithdrawn

	return standing(instance.State == workloads.InstanceReserved && !removed, done)
}

func holdForResult(instance InstanceRecord, removed bool) Standing {
	return standing(instance.State == workloads.InstanceClaimed && !removed,
		instance.State == workloads.InstanceEnded)
}

// An output part needs a claim, also for a repetition.
func holdForOutput(instance InstanceRecord, removed bool) Standing {
	sent := !removed && !instance.ClaimedAt.IsZero()

	return standing(sent && instance.State == workloads.InstanceClaimed, sent)
}

// holdForWork authorizes preparation before or after a claim, and credentials
// and the input only after a claim. A stop ends all three. A worker that has
// started again reads the input of its claim again, but gets no credentials.
func holdForWork(message Message, instance InstanceRecord, removed bool, run int64) Standing {
	authorizedRun := message != CredentialsMessage || instance.ClaimRun == run
	open := instance.State == workloads.InstanceClaimed ||
		message == PreparationMessage && instance.State == workloads.InstanceReserved

	return standing(authorizedRun && open && instance.StopRequestedAt.IsZero() && !removed, false)
}

// standing holds an instance that the message can act on, and otherwise repeats the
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
// because a lost answer would leave an instance that nobody ends.
func holdForClaim(
	instance InstanceRecord,
	worker WorkerRow,
	claim workloads.Claim,
	named bool,
) Standing {
	switch {
	case claim.Run < worker.Run:
		return NotHeld
	case instance.State == workloads.InstanceEnded:
		return Repeats
	case worker.Removed || !named || claim.Run != worker.Run:
		return NotHeld
	case instance.State == workloads.InstanceClaimed && instance.ClaimRun <= claim.Run:
		return Repeats
	default:
		return standing(
			instance.State == workloads.InstanceReserved && instance.StopRequestedAt.IsZero(),
			false,
		)
	}
}
