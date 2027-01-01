// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package agents

import (
	"regexp"
	"slices"
	"strings"

	"go.tbhb.dev/afakt/internal/modules/models"
)

const (
	maxPrompt = 256 << 10 // Bytes. Temporal keeps up to 2 MiB, and JSON can make 6 of one.
	// agy cuts a longer message at about 191,500 bytes, and still reports success.
	maxAgyPrompt = 184 << 10
)

// A model's name can be left out, and can't start like an option of a command. It can't
// have //, so it isn't a URL, which the launch's records would keep.
var modelName = regexp.MustCompile(`^([A-Za-z0-9][A-Za-z0-9._:/\[\]-]{0,63})?$`)

// ExecutionSettings are what a launch asks of its harness.
type ExecutionSettings struct {
	Harness    string
	LLMProfile string // As PROVIDER:NAME.
	// Model and Effort are left to the harness if empty.
	Model, Effort string
	// A nil list allows every command. An empty list allows none.
	AllowedCommands []AllowedCommand
}

// ValidateExecutionSettings returns a [FieldError] with the first setting that no launch
// can have: the harness, the profile, the model, the effort, or the list of commands. The
// error doesn't repeat what's in a setting. It says nothing about the image, which has to
// pass tests of its own before it gets a list of commands.
func ValidateExecutionSettings(settings ExecutionSettings) error {
	profile, profileErr := models.ParseRef(settings.LLMProfile)
	provider := providerOf(settings.Harness)

	return firstInvalid([]fieldCheck{
		{provider != "", "harness"},
		{profileErr == nil && profile.Provider == provider, "llmProfile"},
		{modelName.MatchString(settings.Model) && !strings.Contains(settings.Model, "//"), "model"},
		{
			slices.Contains([]string{"", "low", "medium", "high", "xhigh", "max"}, settings.Effort),
			"effort",
		},
		{validCommands(settings.Harness, settings.AllowedCommands), AllowedCommandsField},
	})
}

// fieldCheck says whether the field of a name is within its limit.
type fieldCheck struct {
	valid bool
	name  string
}

// firstInvalid returns a [FieldError] for the first check that fails.
func firstInvalid(checks []fieldCheck) error {
	for _, field := range checks {
		if !field.valid {
			return &FieldError{Field: field.name}
		}
	}

	return nil
}

// PromptLimit returns the most bytes of a prompt for a harness.
func PromptLimit(harness string) int {
	if harness == Agy {
		return maxAgyPrompt
	}

	return maxPrompt
}

func validCommands(harness string, list []AllowedCommand) bool {
	if list == nil {
		return true
	}

	if harness == Agy {
		return false // Nothing enforces a list in agy.
	}

	_, err := ParseAllowedCommands(commandList(list))

	return err == nil
}

// providerOf returns the LLM provider that a harness needs, or nothing for a harness
// that no launch can run.
func providerOf(harness string) models.Provider {
	switch harness {
	case Claude:
		return models.ClaudeCode
	case Codex:
		return models.Codex
	case Agy:
		return models.Agy
	default:
		return ""
	}
}
