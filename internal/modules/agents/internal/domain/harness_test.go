// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package domain_test

import (
	"encoding/json/v2"
	"slices"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/agents"
	"go.tbhb.dev/afakt/internal/modules/agents/internal/domain"
)

const prompt = "- fix it\n"

func asked(harness, model, effort string) agents.Launch {
	return agents.Launch{
		LaunchID:         "",
		Harness:          harness,
		LLMProfile:       "claude-code:primary",
		ImageDigest:      "",
		Prompt:           prompt,
		TimeLimitSeconds: 60,
		Model:            model,
		Effort:           effort,
	}
}

// The hooks that check a launch's list of commands, as each harness takes them.
const (
	claudeHook = `[{"matcher":"Bash|PowerShell","hooks":[{"type":"command",` +
		`"command":"/usr/local/bin/af agent check-command || exit 2","timeout":10,"onFailure":"block"}]}]`
	claudeHookSettings = `{"disableAllHooks":false,"hooks":{"PreToolUse":` + claudeHook +
		`,"PreSkillShellCommand":` + claudeHook + `}}`
	codexHook = `hooks.PreToolUse=[{matcher="Bash",hooks=[{type="command",` +
		`command="/usr/local/bin/af agent check-command || exit 2",timeout=10,onFailure="block"}]}]`
)

const ceiling = "CLAUDE_CODE_PRINT_BG_WAIT_CEILING_MS=0"

// The model and effort of a launch that names them.
const model, effort = "big", "max"

// claudeArguments are those of Claude Code, with prefix before its name and rest after
// the options that every launch has.
func claudeArguments(prefix []string, rest ...string) []string {
	argv := append([]string{"env", ceiling}, prefix...)
	argv = append(argv, "claude", "-p", "--dangerously-skip-permissions",
		"--strict-mcp-config", "--mcp-config", `{"mcpServers":{}}`)

	return append(argv, rest...)
}

// codexArguments are those of Codex, with prefix before its name and rest after the
// options that every launch has.
func codexArguments(prefix []string, rest ...string) []string {
	return slices.Concat(prefix, []string{
		"codex", "exec", "--json", "--skip-git-repo-check", "--ignore-user-config",
		"--dangerously-bypass-approvals-and-sandbox",
	}, rest)
}

func agyArguments(rest ...string) []string {
	return append([]string{
		"agy", "--dangerously-skip-permissions", "--sandbox=false",
		"--input-format", "stream-json", "--output-format", "stream-json",
	}, rest...)
}

// Each harness gets these arguments and no others. They have the model and effort that
// a launch names, and never the prompt.
func TestCommand(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		harness, model, effort string
		want                   []string
	}{
		{agents.Claude, "", "", claudeArguments(nil)},
		{agents.Claude, model, effort, claudeArguments(nil, "--model", model, "--effort", effort)},
		{agents.Codex, "", "", codexArguments(nil, "-")},
		{agents.Codex, model, effort, codexArguments(nil, "-m", model, "--effort", effort, "-")},
		{agents.Agy, "", "", agyArguments()},
		{agents.Agy, model, effort, agyArguments("--model", model, "--effort", effort)},
	} {
		got := domain.Command(asked(test.harness, test.model, test.effort))
		if !slices.Equal(got, test.want) {
			t.Errorf("%s %q %q: %q, want %q", test.harness, test.model, test.effort, got, test.want)
		}
	}
}

// With a list, even an empty one, Claude Code and Codex get the list and the hook. agy
// takes none.
func TestCommandList(t *testing.T) {
	t.Parallel()

	for list, commands := range map[string][]agents.AllowedCommand{
		"AFAKT_ALLOWED_COMMANDS=[]":                  {},
		`AFAKT_ALLOWED_COMMANDS=[{"command":"cat"}]`: {{Command: "cat", RefusedOptions: nil}},
	} {
		for harness, want := range map[string][]string{
			agents.Claude: claudeArguments([]string{list}, "--setting-sources", "",
				"--settings", claudeHookSettings, "--model", model, "--effort", effort),
			agents.Codex: codexArguments([]string{"env", list}, "-m", model, "--effort", effort,
				"-c", codexHook, "-c", `projects={"/workspace"={trust_level="untrusted"}}`,
				"--dangerously-bypass-hook-trust", "-"),
			agents.Agy: agyArguments("--model", model, "--effort", effort),
		} {
			launch := asked(harness, model, effort)
			launch.HarnessSettings.AllowedCommands = commands

			if got := domain.Command(launch); !slices.Equal(got, want) {
				t.Errorf("%s: %q, want %q", harness, got, want)
			}
		}
	}
}

// Claude Code and Codex read the prompt as it is, and agy reads it in one line of JSON.
func TestInput(t *testing.T) {
	t.Parallel()

	for _, harness := range []string{agents.Claude, agents.Codex} {
		got, err := domain.Input(asked(harness, "", ""))
		if err != nil || string(got) != prompt {
			t.Errorf("%s: %q, %v", harness, got, err)
		}
	}

	var event struct {
		Event   string `json:"event"`
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	}

	input, err := domain.Input(asked(agents.Agy, "", ""))
	if err != nil {
		t.Fatal(err)
	}

	line, ended := strings.CutSuffix(string(input), "\n")

	err = json.Unmarshal([]byte(line), &event)
	if err != nil || !ended || strings.Contains(line, "\n") || event.Event != "user" ||
		event.Message.Content != prompt {
		t.Errorf("%q: %v", line, err)
	}
}
