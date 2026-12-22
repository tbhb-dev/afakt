// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workload

import "time"

// ExecState records the lifecycle of a command in a workload.
type ExecState string

// Exec states.
const (
	ExecStarting ExecState = "starting"
	ExecRunning  ExecState = "running"
	ExecExited   ExecState = "exited"
	ExecFailed   ExecState = "failed"
	ExecLost     ExecState = "lost"
)

// Exec holds the command's persistent specification and outcome.
type Exec struct {
	ID, WorkloadID, AgentLaunchID, Container, DebugContainerID string
	SpecDocument, TraceID                                      string
	CreatedAt, UpdatedAt, EndedAt                              time.Time
	Outcome                                                    ExecOutcome
}

// ExecOutcome holds the state and optional terminal status of an exec.
type ExecOutcome struct {
	State              ExecState
	ExitCode           *int
	ExitSignal, Reason string
}

// CanTransition reports whether the command can move to the next state.
func (state ExecState) CanTransition(next ExecState) bool {
	switch state {
	case ExecStarting:
		return next == ExecRunning || next == ExecFailed || next == ExecLost
	case ExecRunning:
		return next == ExecExited || next == ExecLost
	case ExecExited, ExecFailed, ExecLost:
		return false
	default:
		return false
	}
}
