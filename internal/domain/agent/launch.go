// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package agent

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"regexp"
	"slices"
	"strconv"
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
	// ErrPromptTooLarge is a launch with a prompt over its harness's limit.
	ErrPromptTooLarge Error = "the prompt is over 256 KiB, or 184 KiB for agy"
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

// FieldError is an [ErrInvalidLaunch] about one field.
type FieldError struct{ Field string }

func (e *FieldError) Error() string { return string(ErrInvalidLaunch) + ": " + e.Field }

func (e *FieldError) Unwrap() error { return ErrInvalidLaunch }

const (
	maxPrompt = 256 << 10 // Bytes. Temporal keeps up to 2 MiB, and JSON can make 6 of one.
	// agy cuts a longer message at about 191,500 bytes, and still reports success.
	maxAgyPrompt = 184 << 10
	// maxFieldName is how many bytes of an unknown field's name an error repeats.
	maxFieldName = 64
)

var (
	imageDigest = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
	// A model's name can be left out, and can't start like an option of a command.
	modelName = regexp.MustCompile(`^([A-Za-z0-9][A-Za-z0-9._:/\[\]-]{0,63})?$`)
)

// CommandImages returns the digests tested with the command hook in a workload.
func CommandImages() []string {
	return []string{
		// The arm64 manifest of afakt-workload-agents v0.1.0-dev.8462_77d2579. Its index isn't
		// here, because that would let in the image for amd64, which hasn't passed the tests.
		"sha256:578f28ba0712493b2eaa7f4c2cc9d13d87b63d98cab9ad8442f63de961f59452",
	}
}

// AllowedCommandsField names the list in a request and in a stored launch.
const AllowedCommandsField = "harness_settings.allowed_commands"

// The harnesses that a launch can run.
const (
	Claude = "claude"
	Codex  = "codex"
	Agy    = "agy"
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
	// Model and Effort say which model the harness uses, and how hard it reasons. An
	// empty one is left to the harness.
	//exhaustruct:optional
	Model string `json:"model,omitzero"`
	//exhaustruct:optional
	Effort string `json:"effort,omitzero"`

	// A nil list allows everything. An empty list allows nothing.
	//exhaustruct:optional
	HarnessSettings struct {
		AllowedCommands []AllowedCommand `json:"allowed_commands,omitzero"`
	} `json:"harness_settings,omitzero"`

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
			"launch_id", "worker", "harness", "llm_profile", "image_digest", "prompt",
			"time_limit_seconds", "repository_commit", "model", "effort", "harness_settings",
		},
		2: {"allowed_commands"},
		4: {"command", "refused_options"},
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
		case "harness_settings", "allowed_commands":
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
	if l.HarnessSettings.AllowedCommands == nil {
		return ""
	}

	data, err := json.Marshal(l.HarnessSettings.AllowedCommands)
	if err != nil {
		return "" // ParseAllowedCommands refuses this in Validate.
	}

	return string(data)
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

// Validate returns an [ErrInvalidLaunch] that names a field that this afakt doesn't
// know, or else the first field outside its limit, or [ErrPromptTooLarge]. The error
// doesn't repeat what's in a field.
func (l Launch) Validate() error {
	launchID, idErr := typeid.Parse("agent_launch", l.LaunchID)
	profile, profileErr := llmprofile.ParseRef(l.LLMProfile)
	provider := providerOf(l.Harness)

	for _, field := range []struct {
		valid bool
		name  string
	}{
		// First: an older afakt can't tell what the rest means.
		{l.invalidField == "", l.invalidField},
		{idErr == nil && launchID == l.LaunchID, "launch_id"},
		{workload.ValidWorkerName(l.Worker), "worker name"},
		{provider != "", "harness"},
		{profileErr == nil && profile.Provider == provider, "llm_profile"},
		{modelName.MatchString(l.Model), "model"},
		{slices.Contains([]string{"", "low", "medium", "high", "xhigh", "max"}, l.Effort), "effort"},
		{l.validCommands(), AllowedCommandsField},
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
			return &FieldError{Field: field.name}
		}
	}

	if len(l.Prompt) > l.promptLimit() {
		return ErrPromptTooLarge
	}

	return nil
}

func (l Launch) promptLimit() int {
	if l.Harness == Agy {
		return maxAgyPrompt
	}

	return maxPrompt
}

func (l Launch) validCommands() bool {
	if l.HarnessSettings.AllowedCommands == nil {
		return true
	}

	if l.Harness == Agy {
		return false // Nothing enforces a list in agy.
	}

	_, err := ParseAllowedCommands(l.CommandList())

	return err == nil
}

// providerOf returns the LLM provider that a harness needs, or nothing for a harness
// that no launch can run.
func providerOf(harness string) llmprofile.Provider {
	switch harness {
	case Claude:
		return llmprofile.ClaudeCode
	case Codex:
		return llmprofile.Codex
	case Agy:
		return llmprofile.Agy
	default:
		return ""
	}
}
