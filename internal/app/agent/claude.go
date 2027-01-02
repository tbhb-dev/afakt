// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package agent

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
