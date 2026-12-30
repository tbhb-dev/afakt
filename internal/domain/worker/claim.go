// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package worker

import "time"

// Receipt is the server's answer to a claim, which lets the worker boot the
// start. A repeated claim gets the same one. Only Stopped can change, from false
// to true.
type Receipt struct {
	// Control is the claim's number in the worker's sequence of claims and stops.
	Control int64
	// Run is the one of the worker's program that claimed.
	Run       uint64
	ClaimedAt time.Time
	// Deadline is when the command has to end. It's zero without a limit.
	Deadline time.Time
	// ExpiresAt is when the workload's time to live ends. It's zero without one.
	ExpiresAt time.Time
	// Stopped says that somebody has stopped the start since.
	Stopped bool
}

// Disposition is what stands for a start that has ended.
type Disposition struct{ Outcome, Reason string }

// ClaimAnswer has a receipt, or the disposition of a start that has ended and
// that nobody may boot.
type ClaimAnswer struct {
	Receipt Receipt
	Ended   *Disposition
	// Command is the main process that a receipt lets the worker boot. Empty
	// runs the image's own command.
	Command []string
}

// Intent is what a worker stores about a start before it claims it: who claims
// which reservation, and what the preparation said the start needs. The run of a
// claim is the one of the moment, so the intent doesn't keep it.
type Intent struct {
	Claim
	Preparation
}
