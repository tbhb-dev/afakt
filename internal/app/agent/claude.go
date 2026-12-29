// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package agent

// claude is a run of Claude Code, whose standard output is its answer.
func claude(model, effort string) harness {
	// Keep one extra byte from each stream to detect overflow.
	stdout := make(output, 0, maxStdout+1)
	stderr := make(output, 0, maxStderr+1)

	return harness{
		argv: claudeCommand(model, effort), stdout: &stdout, stderr: &stderr,
		read: func() report {
			return report{
				stdout:     string(stdout[:min(len(stdout), maxStdout)]),
				stderr:     string(stderr[:min(len(stderr), maxStderr)]),
				truncated:  len(stdout) > maxStdout || len(stderr) > maxStderr,
				unfinished: false, // Its exit status says it all.
			}
		},
	}
}

// claudeCommand runs Claude Code once, with the prompt from its standard input. It uses
// its tools without asking, because the workload is its sandbox. It starts none of the
// MCP servers that a repository names.
func claudeCommand(model, effort string) []string {
	return chosen([]string{
		// Without a limit, it waits for its background tasks before it ends.
		"env", "CLAUDE_CODE_PRINT_BG_WAIT_CEILING_MS=0",
		"claude", "-p", "--dangerously-skip-permissions",
		"--strict-mcp-config", "--mcp-config", `{"mcpServers":{}}`,
	}, "--model", model, effort)
}
