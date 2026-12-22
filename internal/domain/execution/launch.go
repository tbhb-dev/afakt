// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package execution

import (
	"errors"
	"time"

	"go.tbhb.dev/afakt/internal/domain/workload"
)

// LaunchRequest records the caller's intent.
type LaunchRequest struct {
	ID, Project string
	Spec        LaunchSpec
}

// LaunchSpec describes one invocation or session.
type LaunchSpec struct {
	Kind, Harness, Model, Effort, Account, RunUser string
	Repository, Ref, PromptRef                     string
	WorkKey                                        string
	QueueTimeout                                   time.Duration
	ContextFiles                                   []ContextFile
	Outputs                                        []string
	Image                                          string
	Resources                                      workload.Resources
	Timeout                                        time.Duration
	Predecessor                                    string
}

// ContextFile names a read-only input artifact.
type ContextFile struct{ Name, ArtifactRef string }

// AgentLaunch tracks one attempt.
type AgentLaunch struct {
	ID, Project, RequestID, WorkloadID string
	Spec                               LaunchSpec
	Phase                              Phase
	Outcome                            Outcome
	Reason                             Reason
}

// Phase is the current step of a launch.
type Phase string

// Outcome classifies a terminal result.
type Outcome string

// Reason explains an outcome.
type Reason string

// Phase values.
const (
	Queued       Phase = "queued"
	Placing      Phase = "placing"
	Provisioning Phase = "provisioning"
	Running      Phase = "running"
	Idle         Phase = "idle"
	Stopping     Phase = "stopping"
	Ended        Phase = "ended"
)

// Outcome values.
const (
	Succeeded    Outcome = "succeeded"
	SessionEnded Outcome = "ended"
	Failed       Outcome = "failed"
	Cancelled    Outcome = "cancelled"
	TimedOut     Outcome = "timed-out"
	Lost         Outcome = "lost"
	Refused      Outcome = "refused"
)

// Reason values.
const (
	IdleTimeout       Reason = "idle-timeout"
	SessionTurns      Reason = "session-turns"
	KilledIdle        Reason = "killed-idle"
	HarnessError      Reason = "harness-error"
	RateLimited       Reason = "rate-limited"
	UsageLimit        Reason = "usage-limit"
	Auth              Reason = "auth"
	PermissionDenied  Reason = "permission-denied"
	MaxTurns          Reason = "max-turns"
	Budget            Reason = "budget"
	ToolFailed        Reason = "tool-failed"
	BackgroundStopped Reason = "background-stopped"
	OutputMissing     Reason = "output-missing"
	OutputInvalid     Reason = "output-invalid"
	CommitMade        Reason = "commit-made"
	WorkloadFailed    Reason = "workload-failed"
	Killed            Reason = "killed"
	Timeout           Reason = "timeout"
	WorkerLost        Reason = "worker-lost"
	GuestLost         Reason = "guest-lost"
	AccountBlocked    Reason = "account-blocked"
	UnknownAccount    Reason = "unknown-account"
	NoCapacity        Reason = "no-capacity"
	Twin              Reason = "twin"
	InvalidModel      Reason = "invalid-model"
	PromptTooLarge    Reason = "prompt-too-large"
	WorkloadReleased  Reason = "workload-released"
	WorkloadBusy      Reason = "workload-busy"
	NoConversation    Reason = "no-conversation"
)

// ErrTransition indicates an invalid phase change.
var ErrTransition = errors.New("invalid launch phase transition")

// Transition returns a copy and leaves the original unchanged on rejection.
func (l AgentLaunch) Transition(next Phase) (AgentLaunch, error) {
	switch {
	case next == Stopping && canStop(l.Phase),
		l.Phase == Queued && next == Placing,
		l.Phase == Placing && next == Provisioning,
		l.Phase == Provisioning && next == Running,
		l.Phase == Stopping && next == Ended,
		l.Spec.Kind == "session" && sessionStep(l.Phase, next):
		l.Phase = next

		return l, nil
	default:
		return l, ErrTransition
	}
}

func canStop(phase Phase) bool {
	return phase == Queued || phase == Placing || phase == Provisioning || phase == Running
}

func sessionStep(from, to Phase) bool {
	return from == Running && to == Idle || from == Idle && (to == Running || to == Stopping)
}

// Workload holds the ordered launch chain for a persistent workspace.
type Workload struct {
	ID, Project, Type   string
	LaunchIDs           []string
	Generation          uint64
	Releasing, Released bool
	Lost                bool //exhaustruct:optional // Its guest is gone: never booted again.
	Workspace           WorkspaceStatus
}

// Agent is the workload type for agent launches.
const Agent = "agent"

// WorkspaceStatus describes the checkout and whether a launch owns it.
type WorkspaceStatus struct {
	Repository, StartSHA string
	Busy                 bool
}
