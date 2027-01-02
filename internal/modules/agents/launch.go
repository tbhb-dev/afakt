// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package agents

import (
	"encoding/json/v2"
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/platform/agentheader"
	"go.tbhb.dev/afakt/internal/platform/typeid"
)

var imageDigest = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

// AllowedCommandsField names the list in a request and in a stored launch.
const AllowedCommandsField = "harnessSettings.allowedCommands"

// The harnesses that a launch can run.
const (
	Claude = "claude"
	Codex  = "codex"
	Agy    = "agy"
)

// Launch asks for one run of a coding agent, in a new workload. Its JSON is the request
// that the server keeps.
type Launch struct {
	// LaunchID is an agent_launch TypeID. It isn't part of the request.
	LaunchID string `json:"-"`
	// Requester is the caller that the server verified.
	Requester   string `json:"-"` //exhaustruct:optional
	Harness     string `json:"harness"`
	LLMProfile  string `json:"llmProfile"` // As PROVIDER:NAME.
	ImageDigest string `json:"imageDigest"`
	Prompt      string `json:"prompt"`
	// TimeLimitSeconds is the longest that the run may take.
	TimeLimitSeconds int `json:"timeLimitSeconds"`

	// Workspace is where the files of /workspace come from, as in a workload's spec.
	// Nil starts empty.
	//exhaustruct:optional
	Workspace *workloads.JobWorkspace `json:"workspace,omitempty"`
	// Model and Effort say which model the harness uses, and how hard it reasons. An
	// empty one is left to the harness.
	//exhaustruct:optional
	Model string `json:"model,omitzero"`
	//exhaustruct:optional
	Effort string `json:"effort,omitzero"`

	// A nil list allows everything. An empty list allows nothing.
	//exhaustruct:optional
	HarnessSettings HarnessSettings `json:"harnessSettings,omitzero"`
}

// HarnessSettings are what a launch sets of its harness.
type HarnessSettings struct {
	AllowedCommands []AllowedCommand `json:"allowedCommands,omitzero"`
}

// CommandList returns the JSON for the hook, or nothing without a list.
func (l Launch) CommandList() string {
	return commandList(l.HarnessSettings.AllowedCommands)
}

func commandList(list []AllowedCommand) string {
	if list == nil {
		return ""
	}

	data, err := json.Marshal(list)
	if err != nil {
		return "" // ParseAllowedCommands refuses this.
	}

	return string(data)
}

// LaunchRecord is what the server keeps of one launch.
type LaunchRecord struct {
	ProjectID string
	// AgentID is the agent of the task that the launch belongs to.
	//exhaustruct:optional
	AgentID   string
	Launch    Launch
	CreatedAt time.Time
	// RequesterClaims came with the request that created the launch.
	RequesterClaims []agentheader.Claim //exhaustruct:optional
	// WorkloadID and InstanceID are empty until the launch has a workload.
	WorkloadID, InstanceID string
	// TraceParent is the W3C trace context at acceptance. Without a collector,
	// it comes from the caller's traceparent, if valid.
	TraceParent string
	// Result has an empty outcome until the launch ends.
	Result Result
}

// Ended says whether the launch has its result.
func (r LaunchRecord) Ended() bool { return r.Result.Outcome != "" }

// Result is how a [Launch] ended.
type Result struct {
	LaunchID string
	// Requester and RequesterClaims describe the request that created the launch.
	Requester       string              //exhaustruct:optional
	RequesterClaims []agentheader.Claim //exhaustruct:optional
	// Worker is the ID of the worker that ran the launch. It's empty if none claimed it.
	Worker     string
	WorkloadID string
	Outcome    Outcome
	ExitCode   *int // Nil if nobody knows it.
	Stdout     string
	Stderr     string
	Reason     string // Why it didn't succeed, in kebab case.
	// Message explains why it didn't succeed, in afakt's own words, when Reason isn't enough.
	//exhaustruct:optional
	Message string
	// Patch is the stored patch of the run's repository. It's nil without one.
	//exhaustruct:optional
	Patch *workloads.PatchRef
	// ContinuedBy is the ID of the launch that continues this one's work, or empty. Only a
	// read of a launch has it.
	//exhaustruct:optional
	ContinuedBy string
}

// Validate returns an [ErrInvalidLaunch] that names the first field outside its limit,
// or [ErrPromptTooLarge]. The error doesn't repeat what's in a field.
func (l Launch) Validate() error {
	launchID, idErr := typeid.Parse("agent_launch", l.LaunchID)

	err := firstInvalid([]fieldCheck{
		{idErr == nil && launchID == l.LaunchID, "launchID"},
	})
	if err != nil {
		return err
	}

	return l.ValidateRequest()
}

// ValidateRequest is [Launch.Validate] without the check of the ID, for a caller that
// asks for a launch that has none yet.
func (l Launch) ValidateRequest() error {
	err := ValidateExecutionSettings(ExecutionSettings{
		Harness: l.Harness, LLMProfile: l.LLMProfile, Model: l.Model, Effort: l.Effort,
		AllowedCommands: l.HarnessSettings.AllowedCommands,
	})
	if err != nil {
		return err
	}

	err = firstInvalid([]fieldCheck{
		{imageDigest.MatchString(l.ImageDigest), "imageDigest"},
		{
			utf8.ValidString(l.Prompt) && strings.TrimSpace(l.Prompt) != "" &&
				!strings.ContainsRune(l.Prompt, 0),
			"prompt",
		},
		{
			l.TimeLimitSeconds >= MinTimeLimit && l.TimeLimitSeconds <= MaxTimeLimit,
			"timeLimitSeconds",
		},
	})
	if err != nil {
		return err
	}

	err = checkWorkspace(l.Workspace)
	if err != nil {
		return err
	}

	if len(l.Prompt) > PromptLimit(l.Harness) {
		return ErrPromptTooLarge
	}

	return nil
}

// checkWorkspace applies the check of a workload's workspace, and returns what it
// refuses as a [FieldError].
func checkWorkspace(workspace *workloads.JobWorkspace) error {
	err := workloads.CheckWorkspace(workspace)

	refused, found := errors.AsType[*workloads.FieldError](err)
	if !found {
		return err
	}

	return &FieldError{Field: refused.Field, Detail: refused.Detail}
}

// The limits of a launch's working time, in seconds. A request that names none
// gets DefaultTimeLimit.
const (
	MinTimeLimit     = 60
	DefaultTimeLimit = 30 * 60
	MaxTimeLimit     = 2 * 60 * 60
)

const (
	// TakeLimit is how long a launch waits for a worker to claim it, from its submission.
	TakeLimit = time.Hour
	// CleanupLimit is how long a launch waits for its worker to confirm that its
	// workload is gone, after its main process ended or a stop.
	CleanupLimit = time.Minute
)

// Work is the longest that a launch's run may take from its claim, with the boot.
func (l Launch) Work() time.Duration { return time.Duration(l.TimeLimitSeconds) * time.Second }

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
