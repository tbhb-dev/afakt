// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package agent

import (
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"go.tbhb.dev/afakt/internal/domain/llmprofile"
	"go.tbhb.dev/afakt/internal/domain/typeid"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

// Error is what can go wrong with a launch.
type Error string

func (e Error) Error() string { return string(e) }

const (
	// ErrInvalidLaunch is a launch with a field outside its limit.
	ErrInvalidLaunch Error = "invalid agent launch"
	// ErrPromptTooLarge is a launch with a prompt over 256 KiB.
	ErrPromptTooLarge Error = "the prompt is over 256 KiB"
	// ErrUnsupportedRepository means that the server can't read the launch's commit.
	ErrUnsupportedRepository Error = "can't use the repository"
	// ErrLaunchUnacknowledged means that a launch may have started, but nothing confirmed it.
	ErrLaunchUnacknowledged Error = "launch start was not acknowledged"
	// ErrLaunchPending means that a launch still ran when the wait for its result ended.
	ErrLaunchPending Error = "the launch is still running"
	// ErrLaunchNotFound means that nothing knows such a launch.
	ErrLaunchNotFound Error = "no such agent launch"
	// ErrNoRepository means that a launch has no repository, or none anymore.
	ErrNoRepository Error = "the launch has no repository"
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
)

const maxPrompt = 256 << 10 // Bytes. Temporal keeps up to 2 MiB, and JSON can make 6 of one.

var imageDigest = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

// The harnesses that a launch can run.
const (
	Claude = "claude"
	Codex  = "codex"
)

// Launch asks a worker to run a coding agent once, in a new workload.
//
//nolint:tagliatelle // afakt's formats use snake_case (naming-004).
type Launch struct {
	LaunchID    string `json:"launch_id"` // An agent_launch TypeID.
	Worker      string `json:"worker"`
	Harness     string `json:"harness"`
	LLMProfile  string `json:"llm_profile"` // As PROVIDER:NAME.
	ImageDigest string `json:"image_digest"`
	Prompt      string `json:"prompt"`
	// TimeLimitSeconds is the longest that the run may take.
	TimeLimitSeconds int `json:"time_limit_seconds"`

	// RepositoryCommit is the commit that /workspace gets. Empty means an empty workspace.
	//exhaustruct:optional
	RepositoryCommit string `json:"repository_commit,omitempty"`
}

// Result is how a [Launch] ended.
//
//nolint:tagliatelle // afakt's formats use snake_case (naming-004).
type Result struct {
	LaunchID   string  `json:"launch_id"`
	Worker     string  `json:"worker"`
	WorkloadID string  `json:"workload_id"`
	Outcome    Outcome `json:"outcome"`
	ExitCode   *int    `json:"exit_code"` // Nil if nobody knows it.
	Stdout     string  `json:"stdout"`
	Stderr     string  `json:"stderr"`
	Reason     string  `json:"reason"` // Why it didn't succeed, in kebab case.
}

// Validate returns an [ErrInvalidLaunch] that names the first field outside its
// limit, or [ErrPromptTooLarge]. The error doesn't repeat what's in the field.
func (l Launch) Validate() error {
	launchID, idErr := typeid.Parse("agent_launch", l.LaunchID)
	profile, profileErr := llmprofile.ParseRef(l.LLMProfile)
	provider := providerOf(l.Harness)

	for _, field := range []struct {
		valid bool
		name  string
	}{
		{idErr == nil && launchID == l.LaunchID, "launch_id"},
		{workload.ValidWorkerName(l.Worker), "worker name"},
		{provider != "", "harness"},
		{profileErr == nil && profile.Provider == provider, "llm_profile"},
		{imageDigest.MatchString(l.ImageDigest), "image_digest"},
		{
			l.RepositoryCommit == "" || workload.CommitFormat(l.RepositoryCommit) != "",
			"repository_commit",
		},
		{
			utf8.ValidString(l.Prompt) && strings.TrimSpace(l.Prompt) != "" &&
				!strings.ContainsRune(l.Prompt, 0),
			"prompt",
		},
		{l.TimeLimitSeconds >= MinTimeLimit && l.TimeLimitSeconds <= MaxTimeLimit, "time_limit_seconds"},
	} {
		if !field.valid {
			return fmt.Errorf("%w: %s", ErrInvalidLaunch, field.name)
		}
	}

	if len(l.Prompt) > maxPrompt {
		return ErrPromptTooLarge
	}

	return nil
}

// providerOf returns the LLM provider that a harness needs, or nothing for a harness
// that no launch can run.
func providerOf(harness string) llmprofile.Provider {
	switch harness {
	case Claude:
		return llmprofile.ClaudeCode
	case Codex:
		return llmprofile.Codex
	default:
		return ""
	}
}
