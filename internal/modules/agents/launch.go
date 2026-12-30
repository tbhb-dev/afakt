// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package agents

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/platform/typeid"
)

// maxFieldName is how many bytes of an unknown field's name an error repeats.
const maxFieldName = 64

var imageDigest = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

// AllowedCommandsField names the list in a request and in a stored launch.
const AllowedCommandsField = "harnessSettings.allowedCommands"

// The harnesses that a launch can run.
const (
	Claude = "claude"
	Codex  = "codex"
	Agy    = "agy"
)

// Launch asks a worker to run a coding agent once, in a new workload.
type Launch struct {
	// LaunchID is an agent_launch TypeID.
	LaunchID    string `json:"launchID"` //nolint:tagliatelle // The server's API writes ID in capitals.
	Worker      string `json:"worker"`
	Harness     string `json:"harness"`
	LLMProfile  string `json:"llmProfile"` // As PROVIDER:NAME.
	ImageDigest string `json:"imageDigest"`
	Prompt      string `json:"prompt"`
	// TimeLimitSeconds is the longest that the run may take.
	TimeLimitSeconds int `json:"timeLimitSeconds"`

	// RepositoryCommit is the commit that /workspace gets. Empty means an empty workspace.
	//exhaustruct:optional
	RepositoryCommit string `json:"repositoryCommit,omitempty"`
	// Model and Effort say which model the harness uses, and how hard it reasons. An
	// empty one is left to the harness.
	//exhaustruct:optional
	Model string `json:"model,omitzero"`
	//exhaustruct:optional
	Effort string `json:"effort,omitzero"`

	// A nil list allows everything. An empty list allows nothing.
	//exhaustruct:optional
	HarnessSettings struct {
		AllowedCommands []AllowedCommand `json:"allowedCommands,omitzero"`
	} `json:"harnessSettings,omitzero"`

	// invalidField keeps what the typed decode would lose.
	//exhaustruct:optional
	invalidField string
}

// UnmarshalJSON decodes the fields that it knows, and keeps the name of the first
// other one for [Launch.Validate]. It doesn't fail for that one, because Temporal
// decodes a launch before any code here can say what's wrong with it.
func (l *Launch) UnmarshalJSON(data []byte) error {
	type fields Launch // Without this method.

	// A name counts only as it's spelled, so another spelling is an unknown field.
	options := jsontext.AllowDuplicateNames(true)

	err := json.Unmarshal(data, (*fields)(l), options)
	if err != nil {
		return fmt.Errorf("decode launch: %w", err)
	}

	l.invalidField = unknownField(data, options)

	return nil
}

// unknownField reads names in order, so a replay gives the same error. The typed
// decode already checked the shape. Only the settings and their list have children
// with names. A null for either mustn't turn into an absent list.
func unknownField(data []byte, options jsontext.Options) string {
	known := map[int][]string{
		1: {
			"launchID", "worker", "harness", "llmProfile", "imageDigest", "prompt",
			"timeLimitSeconds", "repositoryCommit", "model", "effort", "harnessSettings",
		},
		2: {"allowedCommands"},
		4: {"command", "refusedOptions"},
	}
	decoder := jsontext.NewDecoder(bytes.NewReader(data), options)
	_, _ = decoder.ReadToken() // The object's brace, or a null.

	var invalid string

	for decoder.StackDepth() > 0 {
		token, _ := decoder.ReadToken()
		if token.Kind() != jsontext.KindString {
			continue
		}

		name := token.String()
		if !slices.Contains(known[decoder.StackDepth()], name) {
			return "unknown field " + strconv.QuoteToASCII(name[:min(len(name), maxFieldName)])
		}

		switch name {
		case "harnessSettings", "allowedCommands":
			if decoder.PeekKind() == jsontext.KindNull {
				invalid = AllowedCommandsField
			}
		default:
			_ = decoder.SkipValue()
		}
	}

	return invalid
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

// Result is how a [Launch] ended.
type Result struct {
	LaunchID   string  `json:"launchID"` //nolint:tagliatelle // A result names its launch with a capital ID.
	Worker     string  `json:"worker"`
	WorkloadID string  `json:"workloadID"` //nolint:tagliatelle // The API of afakt spells this abbreviation in capitals.
	Outcome    Outcome `json:"outcome"`
	ExitCode   *int    `json:"exitCode"` // Nil if nobody knows it.
	Stdout     string  `json:"stdout"`
	Stderr     string  `json:"stderr"`
	Reason     string  `json:"reason"` // Why it didn't succeed, in kebab case.
}

// Validate returns an [ErrInvalidLaunch] that names a field that this afakt doesn't
// know, or else the first field outside its limit, or [ErrPromptTooLarge]. The error
// doesn't repeat what's in a field.
func (l Launch) Validate() error {
	launchID, idErr := typeid.Parse("agent_launch", l.LaunchID)

	err := firstInvalid([]fieldCheck{
		// First: an older afakt can't tell what the rest means.
		{l.invalidField == "", l.invalidField},
		{idErr == nil && launchID == l.LaunchID, "launchID"},
		{workloads.ValidWorkerName(l.Worker), "worker name"},
	})
	if err != nil {
		return err
	}

	err = ValidateExecutionSettings(ExecutionSettings{
		Harness: l.Harness, LLMProfile: l.LLMProfile, Model: l.Model, Effort: l.Effort,
		AllowedCommands: l.HarnessSettings.AllowedCommands,
	})
	if err != nil {
		return err
	}

	err = firstInvalid([]fieldCheck{
		{imageDigest.MatchString(l.ImageDigest), "imageDigest"},
		{
			l.RepositoryCommit == "" || workloads.CommitFormat(l.RepositoryCommit) != "",
			"repositoryCommit",
		},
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

	if len(l.Prompt) > promptLimit(l.Harness) {
		return ErrPromptTooLarge
	}

	return nil
}

// The limits of a launch's working time, in seconds. A request that names none
// gets DefaultTimeLimit.
const (
	MinTimeLimit     = 60
	DefaultTimeLimit = 30 * 60
	MaxTimeLimit     = 2 * 60 * 60
)

const (
	takeLimit = time.Hour // For a worker to take the launch, from its submission.
	// cleanupLimit covers the removal, which takes up to 30 seconds after the work, and the
	// look at what's left, which takes up to 5 more.
	cleanupLimit = time.Minute
	recordLimit  = time.Minute // For the workflow to record how the activity ended.
)

// Limits are the times that one launch gets.
type Limits struct {
	Work     time.Duration // For the run, with the boot and a repository's copy.
	Activity time.Duration // For the work and the cleanup after it.
	Wait     time.Duration // For a worker to take the launch. Zero means that no time is left.
	Workflow time.Duration // For the whole launch, from its submission.
}

// Limits returns the times of a valid launch, with passed gone since its submission.
func (l Launch) Limits(passed time.Duration) Limits {
	work := time.Duration(l.TimeLimitSeconds) * time.Second

	return Limits{
		Work: work, Activity: work + cleanupLimit, Wait: max(takeLimit-passed, 0),
		Workflow: takeLimit + work + cleanupLimit + recordLimit,
	}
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
