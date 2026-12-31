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

// Each harness gets the model and effort that a launch names, and no prompt in its command.
func TestCommand(t *testing.T) {
	t.Parallel()

	for harness, want := range map[string][]string{
		agents.Claude: {"env", "CLAUDE_CODE_PRINT_BG_WAIT_CEILING_MS=0", "claude", "-p"},
		agents.Codex:  {"codex", "exec", "--json"},
		agents.Agy:    {"agy", "--dangerously-skip-permissions"},
	} {
		option := "--model"
		if harness == agents.Codex {
			option = "-m"
		}

		plain := domain.Command(asked(harness, "", ""))
		chosen := domain.Command(asked(harness, "big", "max"))

		if !slices.Equal(plain[:len(want)], want) || slices.Contains(plain, option) ||
			slices.Contains(plain, "--effort") {
			t.Errorf("%s: %q", harness, plain)
		}

		joined := strings.Join(chosen, " ")
		if !strings.Contains(joined, option+" big --effort max") ||
			strings.Contains(joined, prompt) {
			t.Errorf("%s: %q", harness, chosen)
		}
	}
}

// With a list, even an empty one, Claude Code and Codex get the list and the hook.
func TestCommandList(t *testing.T) {
	t.Parallel()

	for _, harness := range []string{agents.Claude, agents.Codex} {
		launch := asked(harness, "", "")
		launch.HarnessSettings.AllowedCommands = []agents.AllowedCommand{}

		joined := strings.Join(domain.Command(launch), " ")
		if !strings.Contains(joined, "AFAKT_ALLOWED_COMMANDS=[]") ||
			!strings.Contains(joined, "af agent check-command") {
			t.Errorf("%s: %s", harness, joined)
		}

		if plain := strings.Join(domain.Command(asked(harness, "", "")), " "); strings.Contains(
			plain, "AFAKT_ALLOWED_COMMANDS",
		) {
			t.Errorf("%s without a list: %s", harness, plain)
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
