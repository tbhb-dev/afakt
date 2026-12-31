---
type: Architecture
title: Rendering for each harness
description: What afakt passes to Claude Code, Codex, and Antigravity for each setting of the first build, in both modes, and how well each way is known.
x-afakt-id: 01mb031s4te0eam57ga1mdab5s
x-afakt-architecture-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-29T05:05:00Z"
tags: [afakt, architecture, agents, sessions]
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
| Tried | A trial of the real harness showed the effect, but with an older version, or outside a workload. The table below says which |
| Documented | The vendor's documentation, or the source of the harness or its adapter, says so. Nobody has tried it here |
| Unknown | Neither |

One kind of setting matters most here. A *restriction* is a setting that takes something away: `allowedCommands`, `deniedTools`, and `repositorySettings` with `None` or `Text`. **For those, none of the labels is enough.** afakt accepts one for a harness and mode only after a test in a workload has shown that the combination supports it (proposed). Until then, a spec with it gets an error that has the name of the field. afakt repeats the test when it updates that harness. For a setting that only expresses a wish, such as `model`, documentation is enough.

As for versions, the image has Claude Code 2.1.352, Codex 0.180.0, and Antigravity (`agy`) 1.6.4, without an ACP adapter yet.

| Setting | Claude headless | Claude ACP | Codex headless | Codex ACP | agy headless | agy ACP |
| --- | --- | --- | --- | --- | --- | --- |
| `model` | Tried | Documented | Tried | Documented | Tried | Tried |
| `effort` | Tried | Documented | Tried | Documented | Documented | Unknown |
| `instructions` | Documented | Documented | Documented | Documented | Documented | Documented |
| `allowedCommands` | Tried | Unknown | Tried | Unknown | Unknown | Unknown |
| `deniedTools`: `Web` | Documented | Documented | Documented | Unknown | Unknown | Unknown |
| `deniedTools`: `Subagents` | Documented | Documented | Documented | Unknown | Unknown | Unknown |
| Gateway in `mcpServers` | Tried | Tried | Tried | Tried | Tried | Tried |
| No server from the repository | Tried | Documented | Documented | Unknown | Unknown | Unknown |
| `repositorySettings`: `Text` | Documented | Documented | Documented | Unknown | Unknown | Unknown |
| `repositorySettings`: `None` | Documented | Documented | Unknown for skills | Unknown | Unknown | Unknown |

| Tried cell | What the trial ran |
| --- | --- |
| Claude headless and Codex headless: `model`, `effort`, and `allowedCommands` | The versions of the image, outside a workload, against a program that plays the model's API. The hook was a stand-in for `af agent check-command` |
| `model`, agy headless | `agy` 1.6.5 on x86-64 Linux, outside a workload, which refused a model that it didn't know |
| `model`, agy ACP | `agy` 1.6.0 |
| Gateway, Claude, both modes | Claude Code 2.1.347, and `claude-agent-acp` 0.118.1 |
| Gateway, Codex, both modes | Codex 0.179.0, and `codex-acp` 2.16.1 with Codex 0.178.0 |
| Gateway, agy, both modes | `agy` 1.6.1 |
| No server from the repository, Claude headless | Claude Code 2.1.347 |

For `agy`, the server refuses each restriction. The [order of work](steps.md#trials) lists the tests.

## Commands

| Harness and mode | What the workload starts |
| --- | --- |
| Claude headless | `env CLAUDE_CODE_PRINT_BG_WAIT_CEILING_MS=0 claude -p --dangerously-skip-permissions --strict-mcp-config --mcp-config /etc/afakt/claude/mcp.json --settings /etc/afakt/claude/settings.json`, with the prompt as the input |
| Claude ACP | The adapter `claude-agent-acp`, with `CLAUDE_CODE_EXECUTABLE` set to the image's `claude` |
| Codex headless | `codex exec --json --skip-git-repo-check --dangerously-bypass-approvals-and-sandbox -`, with the prompt as the input |
| Codex ACP | The adapter `codex-acp`, with `CODEX_PATH` set to the image's `codex` |
| agy headless | `agy --dangerously-skip-permissions --sandbox=false --input-format stream-json --output-format stream-json`, with the prompt as one JSON line of the input |
| agy ACP | `agy acp --stdio --dangerously-skip-permissions --sandbox=false` |

- **These commands don't go through a shell.** In the workload, each program has its absolute path. The tables leave it out. The variable in front of `claude` is the one that launches have today. It lets a headless run wait for its background tasks.
- **afakt always writes `mcp.json` and `settings.json`** for headless Claude Code, also when they're empty. Their folder belongs to `root`, so the agent can't change the settings of the harness that runs it.
- **Headless Codex loses `--ignore-user-config`** with the files. That option skips `$CODEX_HOME/config.toml`, where afakt's settings are. afakt [replaces that file](../../workloads/kept-files.md#files-that-a-boot-takes-fresh) before the harness starts.
- **Headless `agy` gets the prompt on its input too,** as `{"event":"user","message":{"content":"…"}}`. An argument can't hold it, because a workload's whole command has a limit of 32 KiB, and a prompt must not go through a workflow. In [trial 6](steps.md#trials), `agy` cut a long prompt and still reported success, so a prompt for `agy` has at most 184 KiB.
- **The Claude ACP adapter gets its options in `session/new`,** in `_meta.claudeCode.options`. Below, *options* means that object.
- **An ACP session must not stop to ask.** After `session/new`, afakt sets the adapter's mode: `bypassPermissions` for Claude Code, and the mode with full access for Codex. `agy` gets that from its option.

## Model and effort

Headless mode takes options, and ACP takes session options. `E` is the harness's word for the spec's `effort`, such as `xhigh` for `XHigh`.

| Harness and mode | `model` | `effort` |
| --- | --- | --- |
| Claude headless | `--model M` | `--effort E` |
| Claude ACP | Session option `model` | Session option `effort` |
| Codex headless | `-m M` | `--effort E` |
| Codex ACP | Session option `model` | Session option `reasoning_effort` |
| agy headless | `--model M` | `--effort E` |
| agy ACP | Session option `model` | Session option `thought_level` |

The adapter's session options get their values from `session/set_config_option`, after `session/new` and before the first prompt. If the adapter refuses the value, the launch ends as `Failed` with the reason `HarnessRefusedSetting` (proposed), and no prompt goes out.

If the spec leaves a value out, afakt passes nothing. The harness then picks its own. The names of models differ for each harness, and `agy` puts a level into some names, such as `gemini-4-neon-high`. Nobody knows yet which values of `thought_level` match those of `effort`. Until a trial has the list, afakt refuses `effort` for `agy` over ACP (proposed).

`--effort` works in the image's Codex, 0.180.0. Older versions may refuse it, as 0.177.4 does.

`CLAUDE_CODE_EFFORT_LEVEL` wins over `--effort`, and `ANTHROPIC_MODEL` may win over a session option. afakt sets neither, and a spec has no field for variables. See [how an image can affect settings](fields.md#restrictions-and-the-image).

If a model doesn't accept the effort, the launch ends with `HarnessFailed`.

## Instructions

| Harness and mode | Where the text goes |
| --- | --- |
| Claude headless | `--append-system-prompt-file /etc/afakt/claude/instructions.md` |
| Claude ACP | `_meta.systemPrompt.append` in `session/new` |
| Codex, both | `developer_instructions` in `~/.codex/config.toml` |
| agy, both | `~/.gemini/GEMINI.md` |

All four add to what the harness has. None replaces its own system prompt. Without `instructions`, afakt writes and passes none of them.

## Allowed commands

One hook calls [`af agent check-command`](allowed-commands.md) before each shell command, and the list is in the variable `AFAKT_ALLOWED_COMMANDS`, set with `env` before the harness.

| Harness and mode | What afakt adds |
| --- | --- |
| Claude headless | `--setting-sources ""`, and in `--settings` (a file from step 5 on) `disableAllHooks: false` with a hook on `PreToolUse` and `PreSkillShellCommand`, matcher `Bash\|PowerShell`, command `/usr/local/bin/af agent check-command \|\| exit 2`, and `onFailure: "block"` |
| Codex headless | `-c 'hooks.PreToolUse=[…]'` with matcher `Bash` and the same command and `onFailure`, `-c 'projects={"/workspace"={trust_level="untrusted"}}'`, and `--dangerously-bypass-hook-trust` |
| Claude ACP, Codex ACP, agy | Refused |

The hook checks the shell commands that the harness starts. A cooperating agent uses the list as guidance. afakt treats the entire VM as hostile and enforces access outside it. [Gaps in the list](allowed-commands.md#gaps-in-the-list) shows what the hook leaves to the harness and the programs it runs. In `agy`, a hook that fails lets the command run, so this design has no way for it.

`--dangerously-bypass-hook-trust` lets every hook that Codex finds run. Without it, Codex skips afakt's own hook with no message, and every command runs. The repository is untrusted, and at the first launch the home folder is new, so the only hook is afakt's. A later launch can find hooks that an earlier one left there, and with the bypass they run. The list is [guidance, and no security boundary](../../workloads/kept-files.md#restrictions-inside-the-guest). What if the agent writes another hook? In [trial 2](steps.md#trials), Codex still refused commands outside the list with planted hooks and settings in the repository.

From step 5 on, the hook can go into `/etc/codex/requirements.toml` instead, with `allow_managed_hooks_only = true`. According to Codex's source, such a hook runs without the bypass, and all others are off.

## Denied tools

| Harness | `Web` | `Subagents` |
| --- | --- | --- |
| Claude, both | `permissions.deny` with `WebSearch` and `WebFetch` in the settings | `permissions.deny` with `Agent` |
| Codex headless | `--web-search disabled` | `--no-subagents`, and `-c features.multi_agent_v2=false` for the newer kind |
| Codex ACP | Refused until a trial | Refused until a trial |
| agy | Refused. `permissions.deny` with `read_url(*)` and `execute_url(*)` may do it | Refused |

**For Codex, these have to be arguments.** A trusted repository's `.codex/config.toml` wins over the one in the home folder, and could turn both tools on again. Arguments win over both files.

For Claude ACP, afakt passes the same names in `disallowedTools` of the options.

**Denying `Web` isn't the same as closing the network.** The web search of Claude Code and Codex runs at the provider, so [network rules](../../workloads/network-policies.md) of the workload don't stop it. The other way round, a denied tool doesn't stop a shell command from reaching the web. An agent without any web access needs both.

## Tools from the gateway

The harness gets at most one Model Context Protocol (MCP) server from afakt. Its name is `afakt`, its address is `https://mcp.afakt.internal/mcp`, and the guest doesn't need a credential for it. At the gateway, `mcpServers` of the spec sets which tools the agent sees. afakt leaves the server out for an empty list. There's no gateway yet. Until there is, the server refuses a list with names.

| Harness and mode | Where the server goes | Time limit for a tool |
| --- | --- | --- |
| Claude headless | `/etc/afakt/claude/mcp.json`, with `--strict-mcp-config` | Progress from the gateway keeps a call open |
| Claude ACP | `mcpServers` of `session/new`, with `strictMcpConfig` in the options | The same |
| Codex, both | `[mcp_servers.afakt]` in `~/.codex/config.toml` | `tool_timeout_sec = 960` |
| agy, both | `~/.gemini/config/mcp_config.json` | `timeoutSeconds: 960` |

**Codex and `agy` get the server from a file, also over ACP.** The request `session/new` has no field for a time limit. In a trial, a server from `session/new` stopped a long call after 285 seconds in Codex and 165 seconds in `agy`, at the deadlines of the trial's gateway. With the same server in the harness's file and 960 seconds there, a call of 420 seconds completed. The trial had no run with the file and without the 960 seconds. It shows that the way through the file works, and not that the setting is the cause.

**Servers of the repository.** afakt's gateway never serves one. Where a harness has a switch, afakt also keeps it from starting:

- **Claude Code:** `--strict-mcp-config`. A trial showed it for headless mode. Over ACP, without it, the planted servers started.
- **Codex:** `/etc/codex/requirements.toml` allows only `afakt`, by its address (proposed). afakt writes this file for each launch and keeps the image's `daemon_updates = false` in it. Codex's documentation says that it disables every other server. It doesn't name servers of a repository or the server that the ACP adapter drives, and it doesn't say that the process never starts. Without that, a trial over ACP loaded a server from `.codex/config.toml`.
- **agy:** nobody has found a switch. A trial loaded servers from `.agents/mcp_config.json` and `.gemini/settings.json` in both modes. Such a server runs inside the workload, with no more rights than a shell command of the agent. afakt doesn't accept restrictions for `agy`, so such a server can't get around one.

## Repository settings

`repositorySettings` says which of the repository's files for a harness it loads. MCP servers aren't part of it.

| Value | Instructions, such as `CLAUDE.md` or `AGENTS.md`, and skills | Settings and hooks |
| --- | --- | --- |
| `All`, the default | Loaded | Loaded |
| `Text`, the default with `allowedCommands` | Depends on the harness | Never |
| `None` | Never | Never |

**A list of commands needs `Text` or `None`,** because a hook or a setting of the repository could get around the list. Text can't, because the hook checks each command that comes from it. It can still influence the agent.

| Harness and mode | `All` | `Text` | `None` |
| --- | --- | --- | --- |
| Claude headless | `--setting-sources user,project,local` | `--setting-sources ""`, which also leaves out the text | The same as `Text` |
| Claude ACP | `settingSources` in the options, with the same values | The same | The same |
| Codex headless | Nothing to add. The image trusts `/workspace` | `trust_level="untrusted"` for `/workspace`, as an argument. Codex then skips `AGENTS.md`, and may load skills | Refused until trial 4 shows that skills stay out |
| Codex ACP | The same | Refused. The adapter read a repository's settings without a trust entry, and it's unknown whether this entry stops it | Refused |
| agy | Nothing to add | Refused, without a known switch | Refused |

With Codex, `All` doesn't run hooks of the repository that nobody has trusted. That's Codex's own rule. For `None`, its source has no switch for the skills of a repository, and its tests keep their folders for an untrusted one.

**The harness obeys what's in the workspace at that moment,** and not only what the commit had. With `All`, that includes a file that the agent itself wrote during the launch. Claude Code and Codex started a program that such a file named.

## Files that afakt writes

The workload writes these [files](fields.md#files-that-afakt-writes) before the main process starts. afakt writes only those that the spec needs.

| Harness | Files |
| --- | --- |
| Claude | `/etc/afakt/claude/settings.json`, `instructions.md`, and `mcp.json` |
| Codex | `~/.codex/config.toml` with `instructions` and the gateway, and `/etc/codex/requirements.toml` with the allowlist and the image's own entry |
| agy | `~/.gemini/GEMINI.md`, `~/.gemini/config/mcp_config.json`, and `~/.gemini/antigravity-cli/settings.json` |

The last file of `agy` is in the image too, with the trust in `/workspace`. If afakt writes it, its file keeps that entry.

## The answer

The adapter reads the stored output after the end, and takes [`answer`](fields.md#the-result) from it:

| Harness, headless | Answer | The turn is complete | The turn failed |
| --- | --- | --- | --- |
| Claude Code | The whole standard output | Exit code 0 | Any other exit code |
| Codex | `text` of the last `item.completed` with an `agent_message`, in the last turn | `turn.completed` | `turn.failed`, or no `turn.completed` |
| agy | `result.response` of the last event `result` | `result.status` is `SUCCESS`, and the response isn't blank | Any other status, a blank response, or no event `result` |

These are the rules of `main`. In `agy`, a `SUCCESS` can come with an empty `response`. It ends as `harness-failed` on `main`, and as `AnswerMissing` in the plan. An event `step_update` with `DONE` only ends a step. The plan is that the adapter doesn't guess about stored output that isn't complete, and ends the launch with `OutputIncomplete`.

On `main`, `OutputReader` in `internal/app/agent/output.go` applies these rules to the two streams as they arrive. **It proves only what's in the lines that it read.** It skips a line of events over 2 MiB, and leaves out a last line that has no newline. It can't tell whether it got a whole stream. For `OutputIncomplete`, the adapter needs evidence from the side that stores the output.

### A stored copy and its limits

`main` reads the harness's two streams while the harness runs, and doesn't store them. The plan is to store a copy of each. These are its limits:

| What the limit counts | Planned | Next to try |
| --- | --- | --- |
| Bytes of one stream | 8 MiB | 16 MiB |
| Bytes of both streams of one instance | 12 MiB | 24 MiB |
| Parts of one instance | 320 | 576 |

**Whether real audits and reviews keep their answers within the planned limits is unproven.** The comparisons so far used synthetic streams. `ci/run/agent-streams.py compare` counts and hashes a stored copy beside its complete stream, and tests in `internal/app/agent` replay both through today's reader. A turn after the first 8 MiB of events isn't in the copy. And today's reader can call a cut copy a success, when the copy ends with an earlier turn that succeeded. A successful reading doesn't show that a copy is complete. The adapter needs other evidence for that.

Before anything reads a stored copy, a trial runs real audits and reviews with all three harnesses on Macs and Linux hosts. If a copy loses a valid answer, the planned limits give way to the next ones.

## Examples

[Examples](example.md) show one spec for all three harnesses, with each command and file, and a second spec with restrictions.
