---
type: RFC Page
title: Examples
description: One agent spec that all three harnesses can express and one with restrictions, with each command and file that afakt renders.
x-afakt-id: 01mb03eyf0e9ktcfjdbkp8dca8
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-29T05:05:00Z"
x-afakt-relations: {part-of: [index.md]}
tags: [agents]
sidebar: {label: Examples, order: 6}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Examples

Both examples run headless, and are what [rendering](rendering.md) gives once `files` exists. `M` stands for a model of the harness.

## One spec for Claude Code, Codex, and agy

```json
{
  "harness": "claude",
  "llm_profile": "claude-code:primary",
  "mode": "headless",
  "model": "M",
  "effort": "high",
  "prompt": "Fix the failing test.",
  "harness_settings": {"instructions": "Run the tests before you finish."},
  "workload": {"resources": {"vcpus": 4, "memory": "8GiB"}}
}
```

For another harness, change `harness`, `llm_profile`, and `model`.

### Claude Code

```text
env CLAUDE_CODE_PRINT_BG_WAIT_CEILING_MS=0 claude -p
  --dangerously-skip-permissions --strict-mcp-config
  --mcp-config /home/ubuntu/.claude/afakt/mcp.json
  --settings /home/ubuntu/.claude/afakt/settings.json
  --setting-sources user,project,local --model M --effort high
  --append-system-prompt-file /home/ubuntu/.claude/afakt/instructions.md
```

`mcp.json` is `{"mcpServers": {}}`, `settings.json` is `{}`, and `instructions.md` is `Run the tests before you finish.`

### Codex

```text
codex exec --json --skip-git-repo-check --dangerously-bypass-approvals-and-sandbox
  -m M --effort high -
```

`/home/ubuntu/.codex/config.toml`:

```toml
developer_instructions = "Run the tests before you finish."
```

### Antigravity

```text
agy --dangerously-skip-permissions --sandbox=false --output-format stream-json
  --model M --effort high -p "Fix the failing test."
```

`/home/ubuntu/.gemini/GEMINI.md` is `Run the tests before you finish.`

## A spec with restrictions

A review gets this `harness_settings` and `prompt` in place of those above. Its repository has the commit to review.

```json
{
  "prompt": "Review the last commit. Don't edit files.",
  "harness_settings": {
    "denied_tools": ["web"],
    "allowed_commands": [
      {"command": "git show", "refused_options": ["--output", "--ext-diff", "--textconv"]},
      {"command": "cat"}
    ]
  }
}
```

In both cases below, `AFAKT_ALLOWED_COMMANDS` has the list as JSON, set with `env` before the program.

### Claude Code

```text
env CLAUDE_CODE_PRINT_BG_WAIT_CEILING_MS=0 AFAKT_ALLOWED_COMMANDS=LIST claude -p
  --dangerously-skip-permissions --strict-mcp-config
  --mcp-config /home/ubuntu/.claude/afakt/mcp.json
  --settings /home/ubuntu/.claude/afakt/settings.json
  --setting-sources "" --model M --effort high
```

`settings.json`:

```json
{
  "disableAllHooks": false,
  "permissions": {"deny": ["WebSearch", "WebFetch"]},
  "hooks": {
    "PreToolUse": [{"matcher": "Bash|PowerShell", "hooks": [
      {"type": "command", "command": "af agent check-command || exit 2", "timeout": 10, "onFailure": "block"}
    ]}],
    "PreSkillShellCommand": [{"matcher": "Bash|PowerShell", "hooks": [
      {"type": "command", "command": "af agent check-command || exit 2", "timeout": 10, "onFailure": "block"}
    ]}]
  }
}
```

### Codex

The value of `-c` is one argument. It's on more than one line here to make it readable.

```text
env AFAKT_ALLOWED_COMMANDS=LIST
codex exec --json --skip-git-repo-check --dangerously-bypass-approvals-and-sandbox
  -m M --effort high
  -c 'hooks.PreToolUse=[{matcher="Bash",hooks=[{type="command",
      command="af agent check-command || exit 2",timeout=10,onFailure="block"}]}]'
  -c 'projects={"/workspace"={trust_level="untrusted"}}'
  --dangerously-bypass-hook-trust -
```

`config.toml` has `web_search = "disabled"`.

### Antigravity

The server doesn't create an agent, and answers `400`:

```json
{
  "code": "invalid-request",
  "errors": [
    {"field": "harness_settings.allowed_commands"},
    {"field": "harness_settings.denied_tools"}
  ]
}
```

The body shows only the parts that matter here.
