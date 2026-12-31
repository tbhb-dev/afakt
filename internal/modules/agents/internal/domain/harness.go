// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package domain

import (
	"encoding/json/jsontext"
	"encoding/json/v2"

	"go.tbhb.dev/afakt/internal/modules/agents"
)

// Command returns the command of the harness that a validated launch names. It's the
// main process of the launch's workload, and reads [Input].
func Command(launch agents.Launch) []string {
	var commands string
	if list := launch.CommandList(); list != "" {
		commands = "AFAKT_ALLOWED_COMMANDS=" + list
	}

	switch launch.Harness {
	case agents.Codex:
		return codexCommand(launch.Model, launch.Effort, commands)
	case agents.Agy:
		return agyCommand(launch.Model, launch.Effort) // It takes no list.
	default:
		return claudeCommand(launch.Model, launch.Effort, commands)
	}
}

// Input returns the standard input of [Command], which has the launch's prompt.
func Input(launch agents.Launch) []byte {
	if launch.Harness == agents.Agy {
		return agyInput(launch.Prompt)
	}

	return []byte(launch.Prompt)
}

// chosen adds the options for the model and effort that a launch names. All harnesses
// call the option for effort --effort.
func chosen(argv []string, modelOption, model, effort string) []string {
	if model != "" {
		argv = append(argv, modelOption, model)
	}

	if effort != "" {
		argv = append(argv, "--effort", effort)
	}

	return argv
}

// claudeCommand runs Claude Code once, with the prompt from its standard input. It uses
// its tools without asking, because the workload is its sandbox. It starts none of the
// MCP servers that a repository names.
func claudeCommand(model, effort, commands string) []string {
	const hook = `[{"matcher":"Bash|PowerShell","hooks":[{"type":"command",` +
		`"command":"/usr/local/bin/af agent check-command || exit 2","timeout":10,"onFailure":"block"}]}]`

	const settings = `{"disableAllHooks":false,"hooks":{"PreToolUse":` + hook +
		`,"PreSkillShellCommand":` + hook + `}}`

	// Without a limit, it waits for its background tasks before it ends.
	argv := []string{"env", "CLAUDE_CODE_PRINT_BG_WAIT_CEILING_MS=0"}
	if commands != "" {
		argv = append(argv, commands)
	}

	argv = append(argv, "claude", "-p", "--dangerously-skip-permissions",
		"--strict-mcp-config", "--mcp-config", `{"mcpServers":{}}`)
	if commands != "" {
		argv = append(argv, "--setting-sources", "", "--settings", settings)
	}

	return chosen(argv, "--model", model, effort)
}

// codexCommand runs Codex once, with the prompt from its standard input. It runs
// commands without asking and without a sandbox of its own, because the workload is its
// sandbox. It reads the image's settings, and none from the user's home folder.
func codexCommand(model, effort, commands string) []string {
	argv := chosen([]string{
		"codex", "exec", "--json", "--skip-git-repo-check", "--ignore-user-config",
		"--dangerously-bypass-approvals-and-sandbox",
	}, "-m", model, effort)

	if commands != "" {
		argv = append([]string{"env", commands}, argv...)
		argv = append(argv,
			"-c", `hooks.PreToolUse=[{matcher="Bash",hooks=[{type="command",`+
				`command="/usr/local/bin/af agent check-command || exit 2",timeout=10,onFailure="block"}]}]`,
			"-c", `projects={"/workspace"={trust_level="untrusted"}}`,
			"--dangerously-bypass-hook-trust")
	}

	return append(argv, "-") // The prompt comes from the standard input.
}

// agyCommand runs Antigravity once, with the prompt from its standard input, as
// [agyInput] has it. It runs commands without asking and without a sandbox of its own,
// because the workload is its sandbox.
func agyCommand(model, effort string) []string {
	return chosen([]string{
		"agy", "--dangerously-skip-permissions", "--sandbox=false",
		"--input-format", "stream-json", "--output-format", "stream-json",
	}, "--model", model, effort)
}

// agyInput is the one line that gives agy its prompt. It escapes no more than JSON has
// to, so that the line isn't much longer than the prompt.
func agyInput(prompt string) []byte {
	var event struct {
		Event   string `json:"event"`
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	}

	event.Event, event.Message.Content = "user", prompt

	line, err := json.Marshal(event, jsontext.AllowInvalidUTF8(true))
	if err != nil {
		line = nil // Two strings always encode, and agy fails a run without input.
	}

	return append(line, '\n')
}
