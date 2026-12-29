// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package agent has what a launch of a coding agent asks for, and how it ends.
package agent

// Outcome is how a run ended.
type Outcome string

// The outcomes of a run.
const (
	Succeeded Outcome = "succeeded"
	Failed    Outcome = "failed"
	Cancelled Outcome = "cancelled"
	TimedOut  Outcome = "timed-out"
	Lost      Outcome = "lost"
)
