// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package agentrun describes a run of a coding agent in a local workload: what a
// person asks for, what's kept about the run, and how it ends.
package agentrun

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// SchemaVersion is the schema_version of a [Launch] and a [Result].
const SchemaVersion = "v1"

const (
	maxPrompt     = 1 << 20 // Bytes.
	minTimeout    = time.Minute
	maxTimeout    = 24 * time.Hour
	maxChecks     = 16
	maxCheckBytes = 1024
)

var (
	// A model starts with a letter or a digit, so that no program reads it as an option.
	modelPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._\[\]-]{0,127}$`)
	idPattern    = regexp.MustCompile(`^[A-Za-z0-9]{1,64}$`)
	// The two digests are SHA-1 or SHA-256, as Git writes them.
	copyPattern = regexp.MustCompile(
		"^([0-9a-f]{40}|[0-9a-f]{64}) Copy of commit ([0-9a-f]{40}|[0-9a-f]{64})\n?$",
	)
)

// Errors of agent runs.
var (
	ErrNotFound       = errors.New("agent run not found")
	ErrNoAnswer       = errors.New("the workload of the agent run didn't answer")
	ErrInvalidRequest = errors.New("invalid agent run")
	ErrInvalidID      = errors.New("invalid agent run ID")
	ErrInvalidCopy    = errors.New("the commit isn't a copy of a repository")
)

// Request is what a person asks an agent run to do.
type Request struct {
	Repo    string // The folder of the person's repository.
	Image   string
	Profile string // The LLM profile.
	Model   string
	Effort  string // Empty leaves it to the harness.
	Prompt  string
	Checks  []string      // Commands that run after the agent.
	Timeout time.Duration // For the agent and its checks together.
}

// Launch is what's kept about a run from its start.
//
//nolint:tagliatelle // The file has the names of the plan for agent runs.
type Launch struct {
	SchemaVersion  string   `json:"schema_version"`
	ID             string   `json:"id"` // Of the workload, too.
	Repo           string   `json:"repo"`
	Image          string   `json:"image"`
	Profile        string   `json:"profile"`
	Model          string   `json:"model"`
	Effort         string   `json:"effort"`
	Checks         []string `json:"checks"`
	TimeoutSeconds int64    `json:"timeout_seconds"`

	SourceCommit string    `json:"source_commit"` // In the person's repository.
	BaseCommit   string    `json:"base_commit"`   // The only commit of the copy in the workload.
	CreatedAt    time.Time `json:"created_at"`
}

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

// Check is one check that ran after the agent.
type Check struct {
	Command  string `json:"command"`
	ExitCode int    `json:"exit_code"` //nolint:tagliatelle // errors-and-exit-codes-005.
}

// Result is what's kept about a run that has ended.
//
//nolint:tagliatelle // The file has the names of the plan for agent runs.
type Result struct {
	SchemaVersion string          `json:"schema_version"`
	ID            string          `json:"id"`
	Outcome       Outcome         `json:"outcome"`
	Reason        string          `json:"reason"`    // Why the run didn't succeed.
	ExitCode      *int            `json:"exit_code"` // Of the agent, or nil if nobody knows it.
	Summary       string          `json:"summary"`
	SessionID     string          `json:"session_id"`
	Usage         json.RawMessage `json:"usage,omitempty"` // As the harness reports it.
	Checks        []Check         `json:"checks"`
	Tree          string          `json:"tree"` // The Git tree that the agent left.
	PatchVerified bool            `json:"patch_verified"`
	FinishedAt    time.Time       `json:"finished_at"`
}

// State is where a run is. The state of a finished run is its [Outcome].
type State string

// The states of a run that has no outcome yet.
const (
	Running State = "running"
	Ended   State = "ended" // The run is over, and nobody has collected it yet.
	Unknown State = "unknown"
)

// Summary is one run in a list.
//
//nolint:tagliatelle // The output has the names of the plan for agent runs.
type Summary struct {
	ID         string    `json:"id"`
	State      State     `json:"state"`
	Model      string    `json:"model"`
	CreatedAt  time.Time `json:"created_at"`
	FinishedAt time.Time `json:"finished_at,omitzero"`
}

// Validate returns an [ErrInvalidRequest] that names the first field of request that
// isn't within its limit. The error doesn't repeat what's in the field.
func Validate(request Request) error {
	for _, field := range []struct {
		valid bool
		rule  string
	}{
		{
			request.Repo != "" && !strings.ContainsRune(request.Repo, 0),
			"the repository folder is empty or has a NUL",
		},
		{request.Image != "", "the image is empty"},
		{request.Profile != "", "the LLM profile is empty"},
		{modelPattern.MatchString(request.Model), "the model isn't a model name"},
		{
			slices.Contains([]string{"", "low", "medium", "high", "xhigh", "max"}, request.Effort),
			"the effort isn't low, medium, high, xhigh or max",
		},
		{validText(request.Prompt, maxPrompt), "the prompt isn't 1 byte to 1 MiB of UTF-8 without NUL"},
		{
			request.Timeout >= minTimeout && request.Timeout <= maxTimeout && request.Timeout%time.Second == 0,
			"the time limit isn't 1 minute to 24 hours in whole seconds",
		},
		{len(request.Checks) <= maxChecks, "there are more than 16 checks"},
		{
			!slices.ContainsFunc(request.Checks, func(check string) bool {
				return !validText(check, maxCheckBytes) || strings.ContainsAny(check, "\r\n")
			}),
			"a check isn't one line of 1 to 1,024 bytes of UTF-8 without NUL",
		},
	} {
		if !field.valid {
			return fmt.Errorf("%w: %s", ErrInvalidRequest, field.rule)
		}
	}

	return nil
}

// validText says whether text is 1 to limit bytes of UTF-8 without NUL.
func validText(text string, limit int) bool {
	return text != "" && len(text) <= limit &&
		utf8.ValidString(text) && !strings.ContainsRune(text, 0)
}

// CheckID returns [ErrInvalidID] unless id is 1 to 64 letters and digits, as a
// workload ID is. Such an ID is safe as the name of a folder.
func CheckID(id string) error {
	if !idPattern.MatchString(id) {
		return ErrInvalidID
	}

	return nil
}

// ParseCopy reads the only commit of a repository copy from a line with its
// digest and subject, as "git log --format='%H %s'" prints it. It returns the
// digest as base, and the digest of the commit that was copied as source.
func ParseCopy(line string) (string, string, error) {
	match := copyPattern.FindStringSubmatch(line)
	if match == nil || len(match[1]) != len(match[2]) {
		return "", "", ErrInvalidCopy
	}

	return match[1], match[2], nil
}
