---
type: RFC Page
title: Automatic agent attribution
description: The facts that the everyday command-line program detects about the agent that runs it, how it sends them, and what the server keeps.
x-afakt-id: 01mb7gtzdfetttnrr4jyx7x7pp
x-afakt-relations: {part-of: [index.md]}
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2027-01-01T02:20:00Z"
tags: [security, cli, agents]
sidebar: {label: Attribution, order: 3}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Automatic agent attribution

`af` finds out which agent runs it, and sends that with each request. The agent doesn't run anything for it. These values are claims, which a program can omit or invent. They don't widen what a session may do.

## Detected attributes

`af` never guesses a value. In the table, **seen** means that a check found it on Linux with Claude Code 2.1.346. **Code** means that it comes from reading the tool that writes commit trailers today, without a trial. **Fields seen** means that session files of Codex 0.166.0 have the field.

| Attribute | Claude Code | Codex | agy | Without it |
| --- | --- | --- | --- | --- |
| Harness | `CLAUDECODE` (seen) | `CODEX_THREAD_ID` (code) | `ANTIGRAVITY_CONVERSATION_ID` (code) | The request looks like the person's |
| Version | `AI_AGENT` (seen) | `CODEX_VERSION`, else the session file (code) | `ANTIGRAVITY_LS_VERSION` (code) | Harness alone |
| Session ID | `CLAUDE_CODE_SESSION_ID` (seen) | `CODEX_SESSION_ID` (code) | The root of `ANTIGRAVITY_CONVERSATION_ID`, from agy's folder (code) | Left out |
| Subagent | Only with hooks (code) | `CODEX_THREAD_ID`, if it isn't the session (code) | `ANTIGRAVITY_CONVERSATION_ID`, if it has a parent (code) | Left out |
| Model | The session's transcript, a file (seen) | The session file (code, fields seen) | Only a hook (code) | Left out |
| Effort | `CLAUDE_EFFORT` (seen) | The session file (code) | Only a hook (code) | Left out |
| Surface | `CLAUDE_CODE_ENTRYPOINT` (seen) | The session file (code, fields seen) | `cli`, from the version variable (code) | Left out |

- **Claude Code doesn't have a variable for the model.** `CLAUDE_CODE_EXECPATH` ended in `claude` and not in a version, although commit trailers take the version from it.
- **Nobody ran Codex 0.171.0 or agy 1.6.7 for this.** Their programs contain the names of the variables above. Which of them a command gets needs a trial.
- **Codex's session files from version 0.166.0** have the model in the turn record, and the effort under `collaboration_mode.settings.reasoning_effort`, which was empty. The trailer tool looks for `effort` elsewhere. A trial with a set effort has to show the place.
- **`AI_AGENT` alone** means an agent of an unknown harness.

The values have the form of the [commit trailers](../../engineering/guides/commit-identity.md): the harness is `claude-code`, `codex`, or `antigravity`, with `:VERSION` if known. Claude's model gets `anthropic:` in front, and Codex's `openai:`. agy's model gets what the trailers give it: the provider and model for a name in their table, and otherwise the whole name.

**A failed detection doesn't fail the command.** An error leaves the value out. Detection takes at most 50 ms. `af` reads no more than the last 256 KiB of a harness's file, and drops what it hasn't found in time.

**These files belong to the harnesses and change without notice.** `af` reads only the fields that it knows. A changed file costs a detail, and the command runs as before. After an update of a harness, check the request log, or later `af auth status`.

**One package detects agents.** Today, `IsAgent` in `internal/platform/cli/output.go` and `internal/cmdutil/output.go` looks at `AI_AGENT`, `CLAUDECODE`, and `CODEX_THREAD_ID`. It picks an output format with it, and keeps agents from getting questions. A new package `internal/platform/agentdetect` takes its place, and `IsAgent` goes in the same change. Reading parent processes differs by system. That part belongs in the package for processes below `internal/driver`, or `osdrivers` in the [new layout](../0018-module-layout/index.md).

## A harness that another one started

The inner harness inherits the variables of the outer one. Commit trailers take a fixed order today: agy, then Codex, then Claude Code. When Codex starts Claude Code, they name Codex, which is wrong.

**Proposed: the nearest harness among the parent processes counts.**

1. Without a variable of a harness and without `AI_AGENT`, there's no agent, and detection ends.
2. Otherwise, `af` walks up at most 32 parents. The first one whose program is `claude`, `codex`, or `agy` is the harness, and `af` reads the variables of that one.
3. If the walk doesn't find one, such as under a terminal multiplexer, the variables decide. With those of one harness, it's that one. Otherwise, the harness is `unknown`, without a session.

- **Checked on Linux:** the parents of a command of Claude Code are `bash` and then `claude`. The process names of Codex and agy, and those on macOS, need a trial.
- **Windows:** a snapshot of the processes gives each one its parent. Windows can give a dead parent's ID to a new process, so `af` also compares the start times. Nobody has checked this, also not under Git Bash.
- **The result can be the wrong session.** A terminal multiplexer that an agent started keeps its variables, and `af` then takes a person's command in it for that session's.

## The header

`af` sends one header, `Afakt-Agent`, on each request, with and without a sign-in. `afakt` sends it too (proposed), because it uses the same client.

```text
Afakt-Agent: harness=codex:0.171.0;session=0199c1a2-7b3e-7c11-9a4f-2f6d1e8b5c40;model=openai:gpt-6.1-sol;effort=high;surface=exec
```

- **Fields:** `harness`, `session`, `subagent`, `model`, `effort`, and `surface`, as `key=value` pairs with `;` between them, as in a trailer. Only `harness` is always there.
- **Limits:** a value has at most 128 visible characters of the American Standard Code for Information Interchange (ASCII), without `;` and `,`. The header has at most 1,024 bytes. `effort` is one of the trailer's words.
- **`af` drops a value that breaks a limit.** The request remains valid.
- **The server takes what it can read.** It skips a bad pair, an unknown or repeated key, and what's past the limit. A bad header never makes it refuse the request.

A standard header doesn't fit. `User-Agent` names the program that sends the request. [`baggage`](https://www.w3.org/TR/baggage/) travels on to further services, and libraries for tracing add to it and forward it.

## Storage on the server

| Place | Field | Holds |
| --- | --- | --- |
| The request's log line | `agent.harness`, `agent.session`, `agent.subagent`, `agent.model`, `agent.effort`, `agent.surface` | The claimed values |
| Audit record | [`afakt.claims`](../../engineering/architecture/audit/record.md#claims), one claim for each, with those names | `source_name` is `client`, without checks |
| Launch (proposed) | `requesterClaims` | Those of the request that created it, or of the message that led to it. Lists and reports of runs can show them |
| Each of the three | `agent.session_hash` and `agent.subagent_hash` | See [below](#the-session-id) |

- **The person remains the actor.** A claim never goes into a field that the public schema defines, such as `actor.session` or `ai_agent`.
- **Readers see the session.** A record shows the person and the session, such as "the operator, through a Codex session (claimed)." Text that an agent sent doesn't look as if the person had typed it. A message to a run keeps the claims, also where commands show it.
- **A record without claims isn't proof.** An agent that `af` didn't detect looks like the person.
- **A claim doesn't give a right.** A request from a workload gets its launch and agent from the server's own records, as [RFC-0023](../0023-spiffe-identities/index.md) has it. What it claims about itself doesn't replace them, and its `source_name` is `guest`.

## The session ID

**The server keeps the real ID,** because only that finds a session on the computer. Beside it, the server keeps `sha-256-64:` and the first 16 hex digits of the ID's SHA-256, which is the form in a [commit trailer](../../engineering/guides/commit-identity.md#value-grammar). Public places such as commit messages have only the hash. To find the run behind a commit, search the launches and the audit log for that `session` or `subagent` hash.

## Hooks

Harness and session ID don't need a hook.

| Gap | Proposed |
| --- | --- |
| Claude Code's model | Read the transcript. While a subagent of the session runs, leave the model out, because the transcript can't say which agent ran the command |
| Claude Code's effort | `CLAUDE_EFFORT`. Nobody has checked its value in a subagent |
| Claude Code's subagent | Leave it out. Telling it takes hooks that record each command, matched against the parent processes |
| Codex's model, effort, version, and subagent | The session file and variables, without a hook |
| agy's model and effort | A hook, after a trial |

**The operator installs the hook,** as one entry in their own agy settings. afakt never writes a harness's settings. The hook runs a command of `af`, which saves the model and effort of the conversation in a file that only the operator can read. Later commands read it by the conversation ID. A missing hook, or a changed form, costs these two values, and the command runs as before.

A trial with agy 1.4.12 found that hooks from a project's folder didn't run in print mode. Nobody checked this with 1.6.7, or with a hook in the user's own settings.
