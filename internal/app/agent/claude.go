// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package agent

import "strings"

// claude is a run of Claude Code, whose standard output is its answer.
func claude(model, effort, commands, prompt string) harness {
	// Keep one extra byte of the answer to detect overflow.
	stdout := make(output, 0, maxStdout+1)
	stderr := make(output, 0, maxStderr)

	return harness{
		argv:   claudeCommand(model, effort, commands),
		stdin:  strings.NewReader(prompt),
		stdout: &stdout, stderr: &stderr,
		read: func() report {
			return report{
				stdout:     string(stdout[:min(len(stdout), maxStdout)]),
				stderr:     string(stderr),
				truncated:  len(stdout) > maxStdout,
				unfinished: false, // Its exit status says it all.
			}
		},
	}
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
