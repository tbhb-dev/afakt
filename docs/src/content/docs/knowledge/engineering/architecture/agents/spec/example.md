---
type: Architecture
title: Examples
description: One agent task that all three harnesses can express and one with restrictions, with each command and file that afakt renders.
x-afakt-id: 01mb03eyf0e9ktcfjdbkp8dca8
x-afakt-architecture-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-29T05:05:00Z"
tags: [afakt, architecture, agents]
sidebar: {label: Examples, order: 6}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Examples

Both examples run headless, and are what [rendering](rendering.md) gives once `files` exists. `M` stands for a model of the harness.

## One spec for Claude Code, Codex, and agy

```yaml
# An AgentTask
metadata: {name: find-flaky-test}
spec:
  agent:
    spec:
      harness: claude
      llmProfiles: [claude-code:primary]
      mode: Headless
      model: M
      effort: High
      harnessSettings: {instructions: Give the file and line for each claim.}
  prompt: Find out why the test in ./internal/clock fails sometimes.
  workload:
    template:
      spec:
        worker: studio
        workspace: {folder: {path: /Users/me/src/example, commit: FULL_COMMIT_ID}}
        containers: [{name: main, image: "ghcr.io/example/agent@sha256:DIGEST"}]
```

For another harness, change `harness`, `llmProfiles`, and `model`.

### Claude Code

```text
env CLAUDE_CODE_PRINT_BG_WAIT_CEILING_MS=0 claude -p
  --dangerously-skip-permissions --strict-mcp-config
  --mcp-config /etc/afakt/claude/mcp.json
  --settings /etc/afakt/claude/settings.json
  --setting-sources user,project,local --model M --effort high
  --append-system-prompt-file /etc/afakt/claude/instructions.md
```

`mcp.json` is `{"mcpServers": {}}`, `settings.json` is `{}`, and `instructions.md` is `Give the file and line for each claim.`

### Codex

```text
codex exec --json --skip-git-repo-check --dangerously-bypass-approvals-and-sandbox
  -m M --effort high -
```

`/home/ubuntu/.codex/config.toml`:

```toml
developer_instructions = "Give the file and line for each claim."
```

### Antigravity

```text
agy --dangerously-skip-permissions --sandbox=false --output-format stream-json
  --input-format stream-json --model M --effort high
```

The input is one line: `{"event":"user","message":{"content":"Find out why …"}}`.

`/home/ubuntu/.gemini/GEMINI.md` is `Give the file and line for each claim.`

## A spec with restrictions

A review gets this `harnessSettings` and `prompt` in place of those above. `workspace.folder` has the new commit, and the prompt has the change.

```yaml
spec:
  agent:
    spec:
      harnessSettings:
        deniedTools: [Web, Subagents]
        allowedCommands:
          - {command: git grep, refusedOptions: ["-O", "--open-files-in-pager"]}
          - {command: cat}
  prompt: "Review the change from BASE_ID to HEAD_ID below. The workspace has HEAD_ID. Don't edit files. End with APPROVE or CHANGES.\n\nTHE DIFF"
```

In both cases below, `AFAKT_ALLOWED_COMMANDS` has the list as JSON, set with `env` before the program. There, the key is `refused_options`, as the [check](allowed-commands.md#the-list) reads it.

### Claude Code

```text
env CLAUDE_CODE_PRINT_BG_WAIT_CEILING_MS=0 AFAKT_ALLOWED_COMMANDS=LIST claude -p
  --dangerously-skip-permissions --strict-mcp-config
  --mcp-config /etc/afakt/claude/mcp.json
  --settings /etc/afakt/claude/settings.json
  --setting-sources "" --model M --effort high
```

`settings.json`:

```json
{
  "disableAllHooks": false,
  "permissions": {"deny": ["WebSearch", "WebFetch", "Agent"]},
  "hooks": {
    "PreToolUse": [{"matcher": "Bash|PowerShell", "hooks": [
      {"type": "command", "command": "/usr/local/bin/af agent check-command || exit 2", "timeout": 10, "onFailure": "block"}
    ]}],
    "PreSkillShellCommand": [{"matcher": "Bash|PowerShell", "hooks": [
      {"type": "command", "command": "/usr/local/bin/af agent check-command || exit 2", "timeout": 10, "onFailure": "block"}
    ]}]
  }
}
```

### Codex

The value of `-c` is one argument. It's on more than one line here to make it readable.

```text
env AFAKT_ALLOWED_COMMANDS=LIST
codex exec --json --skip-git-repo-check --dangerously-bypass-approvals-and-sandbox
  -m M --effort high --web-search disabled --no-subagents
  -c features.multi_agent_v2=false
  -c 'hooks.PreToolUse=[{matcher="Bash",hooks=[{type="command",
      command="/usr/local/bin/af agent check-command || exit 2",timeout=10,onFailure="block"}]}]'
  -c 'projects={"/workspace"={trust_level="untrusted"}}'
  --dangerously-bypass-hook-trust -
```

The result has the review in `answer`. The caller looks for `APPROVE` or `CHANGES` at its end.

### Antigravity

The server doesn't create a task, and answers `400`:

```json
{
  "code": "invalid-request",
  "errors": [
    {"field": "spec.agent.spec.harnessSettings.allowedCommands"},
    {"field": "spec.agent.spec.harnessSettings.deniedTools"}
  ]
}
```

The body shows only the parts that matter here.
