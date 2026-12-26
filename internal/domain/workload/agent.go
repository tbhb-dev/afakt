// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workload

import (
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
)

const maxAgentPrompt = 4 << 10 // Bytes.

var (
	workerName  = regexp.MustCompile(`^[a-z][a-z0-9-]{0,62}$`)
	imageDigest = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
)

// ValidWorkerName reports whether name matches the worker name syntax.
func ValidWorkerName(name string) bool { return workerName.MatchString(name) }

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

// LaunchFieldError is an [ErrInvalidLaunch] about one field. It holds nothing of
// what's in the field, so anyone may see its text.
type LaunchFieldError struct{ Field, Limit string }

func (e *LaunchFieldError) Error() string { return e.Field + " " + e.Limit }

func (e *LaunchFieldError) Unwrap() error { return ErrInvalidLaunch }

// Validate returns a [LaunchFieldError] for the first field outside its limit.
func (l AgentLaunch) Validate() error {
	launchID, idErr := typeid.Parse("agent_launch", l.LaunchID)
	profile, profileErr := llmprofile.ParseRef(l.LLMProfile)

	for _, field := range []struct {
		valid       bool
		name, limit string
	}{
		{idErr == nil && launchID == l.LaunchID, "launch_id", "must be an agent_launch ID"},
		{
			workerName.MatchString(l.Worker), "worker",
			"must be 1 to 63 of a-z, 0-9, and hyphens, and start with a letter",
		},
		{l.Harness == "claude", "harness", "must be claude"},
		{
			profileErr == nil && profile.Provider == llmprofile.ClaudeCode, "llm_profile",
			"must be claude-code:NAME, with 1 to 63 of a-z, 0-9, and hyphens after a first letter in NAME",
		},
		{imageDigest.MatchString(l.ImageDigest), "image_digest", "must be sha256: and 64 of 0-9 and a-f"},
		// claude -p -- ends option parsing, so prompts may start with a hyphen.
		{
			len(l.Prompt) <= maxAgentPrompt && utf8.ValidString(l.Prompt) &&
				strings.TrimSpace(l.Prompt) != "" && !strings.ContainsRune(l.Prompt, 0),
			"prompt", "must be at most 4096 bytes of UTF-8, not blank, and without a NUL character",
		},
	} {
		if !field.valid {
			return &LaunchFieldError{Field: field.name, Limit: field.limit}
		}
	}

	return nil
}
