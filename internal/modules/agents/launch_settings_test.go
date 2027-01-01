// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package agents_test

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/modules/agents"
)

// The name of a profile, and a command of one word.
const primary, oneWord = "primary", "cat"

const modelField = "model"

// refusedAt says whether err names field and nothing else, so it repeats no input.
func refusedAt(err error, field string) bool {
	if field == "" {
		return err == nil
	}

	return errors.Is(err, agents.ErrInvalidLaunch) && err.Error() == "invalid agent launch: "+field
}

// Safety: settings are valid only with a known harness and a well-formed profile of that
// harness's provider.
func TestHarnessProvider(t *testing.T) {
	t.Parallel()

	providers := map[string]string{
		agents.Claude: "claude-code",
		agents.Codex:  "codex",
		agents.Agy:    "agy",
	}

	rapid.Check(t, func(trial *rapid.T) {
		harness := rapid.OneOf(
			rapid.SampledFrom(
				[]string{agents.Claude, agents.Codex, agents.Agy, "", "Claude", "gemini"},
			),
			rapid.String(),
		).Draw(trial, "harness")
		provider := rapid.SampledFrom([]string{"claude-code", "codex", "agy", "anthropic", "", "Codex"}).
			Draw(trial, "provider")
		name := rapid.SampledFrom([]string{primary, "a", "", "Primary", "a b", "a:b"}).
			Draw(trial, "name")
		separator := rapid.SampledFrom([]string{":", "", "/"}).Draw(trial, "separator")

		want := ""

		switch {
		case providers[harness] == "":
			want = "harness"
		case provider != providers[harness] || separator != ":" || name != primary && name != "a":
			want = "llmProfile"
		}

		err := agents.ValidateExecutionSettings(agents.ExecutionSettings{
			Harness: harness, LLMProfile: provider + separator + name,
			Model: "", Effort: "", AllowedCommands: nil,
		})
		if !refusedAt(err, want) {
			trial.Fatalf("%q with %q: %v, want %q", harness, provider+separator+name, err, want)
		}
	})
}

// drawn is a value of a setting, and whether a launch can have it.
type drawn[T any] struct {
	value T
	valid bool
}

// drawModel draws a model's name at and around its limit of 64 characters, with a first
// or a later character that it can't have.
func drawModel(trial *rapid.T) drawn[string] {
	const first = "aZ09"

	const later = first + "._:/[]-"

	length := rapid.SampledFrom([]int{1, 2, 63, 64, 65}).Draw(trial, "length")
	name := string(first[rapid.IntRange(0, len(first)-1).Draw(trial, "first")]) +
		rapid.StringOfN(rapid.SampledFrom([]rune(later)), length-1, length-1, -1).
			Draw(trial, "rest")

	switch rapid.SampledFrom([]string{"as it is", "left out", "bad start", "bad byte"}).
		Draw(trial, modelField) {
	case "left out":
		return drawn[string]{"", true}
	case "bad start":
		start := rapid.SampledFrom([]string{"-", ".", "_", ":", "/", "[", "]", " "}).
			Draw(trial, "start")

		return drawn[string]{start + name[1:], false}
	case "bad byte":
		bad := rapid.SampledFrom([]string{"\x00", "\n", "\x1b", " ", "=", "é", "\xff"}).
			Draw(trial, "byte")
		at := rapid.IntRange(0, len(name)).Draw(trial, "at")

		return drawn[string]{name[:at] + bad + name[at:], false}
	default:
		return drawn[string]{name, length <= 64 && !strings.Contains(name, "//")}
	}
}

// drawCommands draws a list of commands: absent, empty, populated, at and past 8 KiB
// when encoded, or with an entry that no list can have.
func drawCommands(trial *rapid.T) drawn[[]agents.AllowedCommand] {
	entry := func(command string, refused ...string) agents.AllowedCommand {
		return agents.AllowedCommand{Command: command, RefusedOptions: refused}
	}
	// [{"command":"…"}] has 16 bytes besides the command.
	const longest = 8<<10 - 16

	return rapid.SampledFrom([]drawn[[]agents.AllowedCommand]{
		{nil, true},
		{[]agents.AllowedCommand{}, true},
		{[]agents.AllowedCommand{entry("git diff", "--output", "-O"), entry("git")}, true},
		{[]agents.AllowedCommand{entry(strings.Repeat("a", longest))}, true},
		{[]agents.AllowedCommand{entry(strings.Repeat("a", longest+1))}, false},
		{[]agents.AllowedCommand{entry(oneWord), entry(oneWord, "-n")}, false},
		{[]agents.AllowedCommand{entry("")}, false},
		{[]agents.AllowedCommand{entry("cat  a")}, false},
		{[]agents.AllowedCommand{entry("cat\x07")}, false},
		{[]agents.AllowedCommand{entry(oneWord, "n")}, false},
		{[]agents.AllowedCommand{entry(oneWord, "-")}, false},
		{[]agents.AllowedCommand{entry(oneWord, "--output=x")}, false},
		{[]agents.AllowedCommand{entry(oneWord, "-\n")}, false},
	}).Draw(trial, "commands")
}

// Safety: a model, an effort, or a list of commands outside its domain is refused by the
// first such setting's name, and the error repeats none of them.
func TestHarnessSettings(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(trial *rapid.T) {
		harness := rapid.SampledFrom([]string{agents.Claude, agents.Codex, agents.Agy}).
			Draw(trial, "harness")
		model := drawModel(trial)
		effort := rapid.SampledFrom([]drawn[string]{
			{"", true},
			{"low", true},
			{"medium", true},
			{"high", true},
			{"xhigh", true},
			{"max", true},
			{"ultra", false},
			{"High", false},
			{"low ", false},
			{"--model", false},
		}).Draw(trial, "effort")
		commands := drawCommands(trial)

		want := ""

		switch {
		case !model.valid:
			want = modelField
		case !effort.valid:
			want = "effort"
		case commands.value != nil && (!commands.valid || harness == agents.Agy):
			want = agents.AllowedCommandsField
		}

		err := agents.ValidateExecutionSettings(agents.ExecutionSettings{
			Harness:         harness,
			Model:           model.value,
			Effort:          effort.value,
			AllowedCommands: commands.value,
			LLMProfile: map[string]string{
				agents.Claude: claudeProfile, agents.Codex: codexProfile, agents.Agy: agyProfile,
			}[harness],
		})
		if !refusedAt(err, want) {
			trial.Fatalf("%q, %q, %q with %d commands: %v, want %q",
				harness, model.value, effort.value, len(commands.value), err, want)
		}
	})
}

// Safety: an absent list of commands and an empty one stay apart in an encoded launch.
func TestCommandPresence(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		list    []agents.AllowedCommand
		encoded string // The list's member of harnessSettings, if any.
		hook    string // What the hook gets.
	}{
		{nil, "", ""},
		{[]agents.AllowedCommand{}, `"allowedCommands":[]`, "[]"},
		{
			[]agents.AllowedCommand{{Command: oneWord, RefusedOptions: nil}},
			`"allowedCommands":[{"command":"cat"}]`, `[{"command":"cat"}]`,
		},
	} {
		launch := validLaunch()
		launch.Prompt = "go"
		launch.HarnessSettings.AllowedCommands = test.list

		data, err := json.Marshal(launch)
		if err != nil {
			t.Fatal(err)
		}

		var decoded agents.Launch

		err = json.Unmarshal(data, &decoded)
		if err != nil {
			t.Fatal(err)
		}

		decoded.LaunchID = launch.LaunchID // The request doesn't have it.

		if strings.Contains(string(data), "allowedCommands") != (test.encoded != "") ||
			!strings.Contains(string(data), test.encoded) || decoded.CommandList() != test.hook ||
			!reflect.DeepEqual(
				decoded.HarnessSettings.AllowedCommands,
				test.list,
			) || decoded.Validate() != nil {
			t.Errorf("%#v: encoded %s, decoded %#v", test.list, data, decoded.HarnessSettings)
		}
	}
}
