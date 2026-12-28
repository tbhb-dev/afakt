// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workload

import (
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"go.tbhb.dev/afakt/internal/domain/agentrun"
	"go.tbhb.dev/afakt/internal/domain/llmprofile"
	"go.tbhb.dev/afakt/internal/domain/typeid"
)

const (
	// ErrInvalidLaunch is a launch with a field outside its limit.
	ErrInvalidLaunch Error = "invalid agent launch"
	// ErrNotStarted marks a failure after which the main process certainly didn't run.
	ErrNotStarted Error = "the main process didn't start"
	// ErrLaunchUnacknowledged means that a launch may have started, but nothing confirmed it.
	ErrLaunchUnacknowledged Error = "launch start was not acknowledged"
	// ErrLaunchPending means that a launch still ran when the wait for its result ended.
	ErrLaunchPending Error = "the launch is still running"
	// ErrLaunchNotFound means that nothing knows such a launch.
	ErrLaunchNotFound Error = "no such agent launch"
	// ErrLaunchUnavailable means that a read of a launch got no answer.
	ErrLaunchUnavailable Error = "the agent launch can't be read now"
	// ErrLaunchNotTaken means that a launch ended before a worker could have got it.
	ErrLaunchNotTaken Error = "no worker took the launch"
	// ErrLaunchOverran means that a launch reached its time limit.
	ErrLaunchOverran Error = "the launch took too long"
	// ErrLaunchSilent means that the worker of a launch stopped reporting.
	ErrLaunchSilent Error = "the launch's worker went silent"
	// ErrLaunchFailed means that a launch ended without a result for another reason.
	ErrLaunchFailed Error = "the launch failed"
	// ErrLaunchUnreadable means that a launch ended with something other than a result.
	ErrLaunchUnreadable Error = "the launch's result isn't one"
	// ErrWorkerPlatform means that this system can't run a named worker yet.
	ErrWorkerPlatform Error = "named workers need macOS for now"
)

const maxAgentPrompt = 4 << 10 // Bytes.

var (
	workerName  = regexp.MustCompile(`^[a-z][a-z0-9-]{0,62}$`)
	imageDigest = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
)

// ValidWorkerName reports whether name matches the worker name syntax.
func ValidWorkerName(name string) bool { return workerName.MatchString(name) }

// CheckWorkerPlatform returns [ErrWorkerPlatform] unless a named worker can run on
// platform, which has its name from a release, such as darwin_arm64.
func CheckWorkerPlatform(platform string) error {
	if strings.HasPrefix(platform, "darwin_") {
		return nil
	}

	return ErrWorkerPlatform
}

// AgentLaunch asks a worker to run a coding agent once, in an empty workload.
//
//nolint:tagliatelle // afakt's formats use snake_case (naming-004).
type AgentLaunch struct {
	LaunchID    string `json:"launch_id"` // An agent_launch TypeID.
	Worker      string `json:"worker"`
	Harness     string `json:"harness"`
	LLMProfile  string `json:"llm_profile"` // As PROVIDER:NAME.
	ImageDigest string `json:"image_digest"`
	Prompt      string `json:"prompt"`
}

// AgentResult is how an [AgentLaunch] ended.
//
//nolint:tagliatelle // afakt's formats use snake_case (naming-004).
type AgentResult struct {
	LaunchID   string           `json:"launch_id"`
	Worker     string           `json:"worker"`
	WorkloadID string           `json:"workload_id"`
	Outcome    agentrun.Outcome `json:"outcome"`
	ExitCode   *int             `json:"exit_code"` // Nil if nobody knows it.
	Stdout     string           `json:"stdout"`
	Stderr     string           `json:"stderr"`
	Reason     string           `json:"reason"` // Why it didn't succeed, in kebab case.
}

// Validate returns an [ErrInvalidLaunch] that names the first field outside its
// limit. The error doesn't repeat what's in the field.
func (l AgentLaunch) Validate() error {
	launchID, idErr := typeid.Parse("agent_launch", l.LaunchID)
	profile, profileErr := llmprofile.ParseRef(l.LLMProfile)

	for _, field := range []struct {
		valid bool
		name  string
	}{
		{idErr == nil && launchID == l.LaunchID, "launch_id"},
		{workerName.MatchString(l.Worker), "worker name"},
		{l.Harness == "claude", "harness"},
		{profileErr == nil && profile.Provider == llmprofile.ClaudeCode, "llm_profile"},
		{imageDigest.MatchString(l.ImageDigest), "image_digest"},
		// claude -p -- ends option parsing, so prompts may start with a hyphen.
		{
			len(l.Prompt) <= maxAgentPrompt && utf8.ValidString(l.Prompt) &&
				strings.TrimSpace(l.Prompt) != "" && !strings.ContainsRune(l.Prompt, 0),
			"prompt",
		},
	} {
		if !field.valid {
			return fmt.Errorf("%w: %s", ErrInvalidLaunch, field.name)
		}
	}

	return nil
}
