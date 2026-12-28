// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package agentrun says how a run of a coding agent ends.
package agentrun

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
