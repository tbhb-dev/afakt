---
type: RFC Page
title: Rendering for each harness
description: What afakt passes to Claude Code, Codex, and Antigravity for each setting of the first build, in both modes, and how well each way is known.
x-afakt-id: 01mb031s4te0eam57ga1mdab5s
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-29T05:05:00Z"
x-afakt-relations: {part-of: [index.md]}
tags: [agents, sessions]
sidebar: {label: Rendering, order: 2}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Rendering for each harness

The adapter of a harness turns the [agent spec](fields.md) into a command, variables, files, and, over the Agent Client Protocol (ACP), requests of the protocol. It works on the server. The workload gets the result and doesn't know which harness it runs.

## Evidence and what the first build accepts

How far can you trust a way of rendering? These labels say:

| Label | Meaning |
| --- | --- |
| Measured | A trial of the real harness showed the effect, with the version in the table below |
| Documented | The vendor's documentation, or the source of the harness or its adapter, says so. Nobody has tried it here |
| Unknown | Neither |

One kind of setting matters most here. A *restriction* is a setting that takes something away: `allowed_commands`, `denied_tools`, and `repository_settings` with `none`. **afakt accepts a restriction for a harness and mode only after a test of the real program has shown it** (proposed). Until then, a spec with it gets an error that has the name of the field. Before a launch with a restriction uses a new version of that harness in the [image](../../engineering/architecture/agents/execution.md#the-image-with-the-harnesses), the test runs again. Documentation is enough for a setting that only expresses a wish, such as `model`.

As for versions, the image has Claude Code 2.1.352, Codex 0.180.0, and Antigravity (`agy`) 1.6.4, without an ACP adapter yet. The next table has the versions behind each measured cell.

| Setting | Claude headless | Claude ACP | Codex headless | Codex ACP | agy headless | agy ACP |
| --- | --- | --- | --- | --- | --- | --- |
| `model` | Measured | Documented | Measured | Documented | Documented | Measured |
| `effort` | Measured | Documented | Measured | Documented | Documented | Unknown |
| `instructions` | Documented | Documented | Documented | Documented | Documented | Documented |
| `allowed_commands` | Measured | Unknown | Measured | Unknown | Unknown | Unknown |
| `denied_tools`: `web` | Documented | Documented | Documented | Documented | Unknown | Unknown |
| `denied_tools`: `subagents` | Documented | Documented | Documented | Documented | Unknown | Unknown |
| Gateway in `mcp_servers` | Measured | Measured | Measured | Measured | Measured | Measured |
| No server from the repository | Measured | Documented | Documented | Unknown | Unknown | Unknown |
| `repository_settings`: `none` | Documented | Documented | Documented | Unknown | Unknown | Unknown |

| Measured cell | Versions of the trial |
| --- | --- |
| Claude headless and Codex headless, each measured setting except the gateway and servers | Those of the image, outside a workload, against a program that plays the model's API |
| `model`, agy ACP | `agy` 1.6.0 |
| Gateway, Claude, both modes | Claude Code 2.1.347, and `claude-agent-acp` 0.118.1 |
| Gateway, Codex, both modes | Codex 0.179.0, and `codex-acp` 2.16.1 with Codex 0.178.0 |
| Gateway, agy, both modes | `agy` 1.6.1 |
| No server from the repository, Claude headless | Claude Code 2.1.347 |

In the first build, tests cover the restrictions for headless Claude Code and Codex. For `agy`, the server refuses each one. The [order of work](steps.md#trials) lists the other tests.

## Commands

| Harness and mode | What the workload starts |
| --- | --- |
| Claude headless | `env CLAUDE_CODE_PRINT_BG_WAIT_CEILING_MS=0 claude -p --dangerously-skip-permissions --strict-mcp-config --mcp-config /etc/afakt/claude/mcp.json --settings /etc/afakt/claude/settings.json`, with the prompt as the input |
| Claude ACP | The adapter `claude-agent-acp`, with `CLAUDE_CODE_EXECUTABLE` set to the image's `claude` |
| Codex headless | `codex exec --json --skip-git-repo-check --dangerously-bypass-approvals-and-sandbox -`, with the prompt as the input |
| Codex ACP | The adapter `codex-acp`, with `CODEX_PATH` set to the image's `codex` |
| agy headless | `agy --dangerously-skip-permissions --sandbox=false --output-format stream-json -p PROMPT` |
| agy ACP | `agy acp --stdio --dangerously-skip-permissions --sandbox=false` |

- **Every path is absolute,** because these commands don't go through a shell. The variable in front of `claude` is the one that launches have today. It lets a headless run wait for its background tasks.
- **afakt always writes `mcp.json` and `settings.json`** for headless Claude Code, also when they're empty. Their folder belongs to `root`, so the agent can't change the settings of the harness that runs it.
- **Headless Codex loses `--ignore-user-config`** with the files. That option skips `$CODEX_HOME/config.toml`, where afakt's settings are. The home folder is new for each launch, so no other user's file is there.
- **Headless `agy` takes the prompt as an argument.** Linux limits one argument to 128 KiB. For that reason, the server refuses a longer prompt for headless `agy` and names `prompt` (proposed), unless a trial shows that `agy` reads it from its input.
- **The Claude ACP adapter gets its options in `session/new`,** in `_meta.claudeCode.options`. Below, *options* means that object.
- **An ACP session must not stop to ask.** After `session/new`, afakt sets the adapter's mode: `bypassPermissions` for Claude Code, and the mode with full access for Codex. `agy` gets that from its option.

## Model and effort

Headless mode takes options, and ACP takes session options.

| Harness and mode | `model` | `effort` |
| --- | --- | --- |
| Claude headless | `--model M` | `--effort E` |
| Claude ACP | Session option `model` | Session option `effort` |
| Codex headless | `-m M` | `--effort E` |
| Codex ACP | Session option `model` | Session option `reasoning_effort` |
| agy headless | `--model M` | `--effort E` |
| agy ACP | Session option `model` | Session option `thought_level` |

The adapter's session options get their values from `session/set_config_option`, after `session/new` and before the first prompt. If the adapter refuses the value, the launch ends as `failed` with the reason `harness-refused-setting` (proposed), and no prompt goes out.

If the spec leaves a value out, afakt passes nothing. The harness then picks its own. The names of models differ for each harness, and `agy` puts a level into some names, such as `gemini-4-neon-high`. Nobody knows yet which values of `thought_level` match those of `effort`. Until a trial has the list, afakt refuses `effort` for `agy` over ACP (proposed).

`--effort` works in the image's Codex, 0.180.0. Older versions may refuse it, as 0.177.4 does.

`CLAUDE_CODE_EFFORT_LEVEL` wins over `--effort`, and `ANTHROPIC_MODEL` may win over a session option. afakt sets neither, and refuses both as variables from a caller or a profile.

## Instructions

| Harness and mode | Where the text goes |
| --- | --- |
| Claude headless | `--append-system-prompt-file /etc/afakt/claude/instructions.md` |
| Claude ACP | `_meta.systemPrompt.append` in `session/new` |
| Codex, both | `developer_instructions` in `~/.codex/config.toml` |
| agy, both | `~/.gemini/GEMINI.md` |

All four add to what the harness has. None replaces its own system prompt. Without `instructions`, afakt writes and passes none of them.

## Allowed commands

This is the design of the plan for the first build of this setting, unchanged.

One hook calls `af agent check-command` before each shell command, and the list is in the variable `AFAKT_ALLOWED_COMMANDS`, set with `env` before the harness.

| Harness and mode | What afakt adds |
| --- | --- |
| Claude headless | `--setting-sources ""`, and in the settings file `disableAllHooks: false` with a hook on `PreToolUse` and `PreSkillShellCommand`, matcher `Bash\|PowerShell`, command `af agent check-command \|\| exit 2`, and `onFailure: "block"` |
| Codex headless | `-c 'hooks.PreToolUse=[…]'` with matcher `Bash` and the same command and `onFailure`, `-c 'projects={"/workspace"={trust_level="untrusted"}}'`, and `--dangerously-bypass-hook-trust` |
| Claude ACP, Codex ACP, agy | Refused |

The list limits the shell commands that the harness starts. It doesn't limit what an allowed program starts itself, edits of files, or web access. It prevents mistakes, and the workload stays the security boundary. In `agy`, a hook that fails lets the command run, so this design has no way for it.

`--dangerously-bypass-hook-trust` lets every hook that Codex finds run. With the repository untrusted and a new home folder, the only hook is afakt's. An earlier trial advised against this option, because hooks of the home folder, the repository, or a plugin could run. Here, none of the three can bring one. Without it, Codex also skips afakt's own hook, with no message, and every command runs.

## Denied tools

| Harness | `web` | `subagents` |
| --- | --- | --- |
| Claude, both | `permissions.deny` with `WebSearch` and `WebFetch` in the settings | `permissions.deny` with `Agent` |
| Codex, both | `web_search = "disabled"` in `config.toml` | `features.multi_agent = false` in `config.toml` |
| agy | Refused. `permissions.deny` with `read_url(*)` and `execute_url(*)` may do it | Refused |

For Claude ACP, afakt passes the same names in `disallowedTools` of the options. A tool that's gone doesn't stop a shell command from reaching the web. For that, the workload has [network rules](../../engineering/architecture/workloads/network-policies.md).

## Tools from the gateway

The harness gets at most one Model Context Protocol (MCP) server from afakt. Its name is `afakt`, its address is `https://mcp.afakt.internal/mcp`, and the guest doesn't need a credential for it. At the gateway, `mcp_servers` of the spec sets which tools a launch sees. afakt leaves the server out for an empty list. There's no gateway yet. Until there is, the server refuses a list with names.

| Harness and mode | Where the server goes | Time limit for a tool |
| --- | --- | --- |
| Claude headless | `/etc/afakt/claude/mcp.json`, with `--strict-mcp-config` | Progress from the gateway keeps a call open |
| Claude ACP | `mcpServers` of `session/new`, with `strictMcpConfig` in the options | The same |
| Codex, both | `[mcp_servers.afakt]` in `~/.codex/config.toml` | `tool_timeout_sec = 960` |
| agy, both | `~/.gemini/config/mcp_config.json` | `timeoutSeconds: 960` |

**Codex and `agy` get the server from a file, also over ACP.** The request `session/new` has no field for a time limit. In a trial, a server from `session/new` stopped a long call after 285 seconds in Codex and 165 seconds in `agy`, at the deadlines of the trial's gateway. With the same server in the harness's file and 960 seconds there, a call of 420 seconds completed. The trial had no run with the file and without the 960 seconds. It shows that the way through the file works, and not that the setting is the cause.

**Servers of the repository.** afakt's gateway never serves one. Where a harness has a switch, afakt also keeps it from starting:

- **Claude Code:** `--strict-mcp-config`. A trial showed it for headless mode. Over ACP, without it, the planted servers started.
- **Codex:** the image's `/etc/codex/requirements.toml` allows only `afakt`, by its address (proposed). Codex's documentation says that it disables every other server. It doesn't name servers of a repository or the server that the ACP adapter drives, and it doesn't say that the process never starts. Without that, a trial over ACP loaded a server from `.codex/config.toml`. The file also stops a server of your own in a `codex` that you start yourself in that image.
- **agy:** nobody has found a switch. A trial loaded servers from `.agents/mcp_config.json` and `.gemini/settings.json` in both modes. Such a server runs inside the workload, with no more rights than a shell command of the agent. afakt doesn't accept restrictions for `agy`, so such a server can't get around one.

## Repository settings

`repository_settings` says whether the harness loads what the repository has for it: instructions such as `CLAUDE.md` or `AGENTS.md`, settings, hooks, and skills. MCP servers aren't part of it. The default is `all`.

| Harness and mode | `all` | `none` |
| --- | --- | --- |
| Claude headless | `--setting-sources user,project,local` | `--setting-sources user`, or `""` with `allowed_commands` |
| Claude ACP | `settingSources` in the options, with the same values | The same |
| Codex headless | Nothing to add. The image trusts `/workspace` | `trust_level="untrusted"` for `/workspace`, with precedence over the image's file |
| Codex ACP | The same | Refused. The adapter read a repository's settings without a trust entry, and it's unknown whether this entry stops it |
| agy | Nothing to add | Refused, without a known switch |

With Codex, `all` doesn't run hooks of the repository that nobody has trusted. That's Codex's own rule. With `none`, its source skips `AGENTS.md` of an untrusted folder. Whether it also skips skills in `.agents/skills` is unknown, so the test of `none` has to plant one. If they still load, the server refuses `repository_settings: none` for Codex (proposed). The one exception is a spec with `allowed_commands`, whose list checks the commands of a skill too.

## Files that afakt writes

The workload writes these [files](fields.md#home-folder-and-files) before the main process starts. afakt writes only those that the spec needs.

| Harness | Files |
| --- | --- |
| Claude | `/etc/afakt/claude/settings.json`, `instructions.md`, and `mcp.json` |
| Codex | `~/.codex/config.toml`, and `/etc/codex/requirements.toml` if the image doesn't have the allowlist |
| agy | `~/.gemini/GEMINI.md`, `~/.gemini/config/mcp_config.json`, and `~/.gemini/antigravity-cli/settings.json` |

The last file of `agy` is in the image too, with the trust in `/workspace`. If afakt writes it, its file keeps that entry.

## Examples

[Examples](example.md) show one spec for all three harnesses, with each command and file, and a second spec with restrictions.
