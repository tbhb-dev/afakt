// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package agents

import "time"

// TaskState is where an agent task is. The server records it with the task, and doesn't
// work it out from the state of a launch.
type TaskState string

// The states of a task. Only [TaskEnded] means that the task is over.
const (
	TaskQueued   TaskState = "queued"
	TaskRunning  TaskState = "running"
	TaskStopping TaskState = "stopping"
	TaskEnded    TaskState = "ended"
)

// Refused is the outcome of a run that the server gave up after it had accepted it.
const Refused Outcome = "refused"

// ErrTaskNotFound means that no agent task has such an ID.
const ErrTaskNotFound Error = "no such agent task"

// Task is what the server keeps of one agent task. One that has ended never changes.
type Task struct {
	// AgentID is an agent TypeID.
	AgentID   string
	ProjectID string
	// LaunchID is the task's newest launch.
	LaunchID  string
	State     TaskState
	CreatedAt time.Time
	// Outcome is empty, and EndedAt is zero, until the task ends.
	Outcome Outcome
	// Reason says why a task waits, or why it didn't succeed, in kebab case.
	Reason   string
	ExitCode *int // Nil if nobody knows it.
	EndedAt  time.Time
}

// TaskEnd is how a [Task] ended.
type TaskEnd struct {
	LaunchID string // The task's newest launch, whose end is the task's.
	Outcome  Outcome
	Reason   string
	ExitCode *int // Nil if nobody knows it.
}
