// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package agent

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
