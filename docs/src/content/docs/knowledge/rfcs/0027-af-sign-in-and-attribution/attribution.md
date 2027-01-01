---
type: RFC Page
title: Automatic agent attribution
description: How the everyday command-line program finds the agent that runs it, what it reads about it, how it sends that, and what the server keeps.
x-afakt-id: 01mb7gtzdfetttnrr4jyx7x7pp
x-afakt-relations: {part-of: [index.md]}
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2027-01-01T02:20:00Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code
      model: anthropic:claude-sonnet-5-6
      at: "2027-01-01T02:20:00Z"
    - role: generated
      harness: claude-code
      model: anthropic:claude-opus-5-6
      at: "2027-01-01T09:40:00Z"
tags: [security, cli, agents]
sidebar: {label: Attribution, order: 3}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Automatic agent attribution

`af` finds out which agent runs it, and sends that with each request. The agent doesn't run anything for it, and the operator doesn't set anything up in a harness. These values are claims, which a program can omit or invent. They don't widen what a session may do.

The sources on this page come from a trial on macOS with Claude Code 2.1.358, Codex 0.180.0, and agy 1.6.7, and on Linux with agy alone.

## Which agent ran the command

**The nearest harness process decides.** `af` walks up its parent processes, at most 32 of them, to the first one whose program is `claude`, `codex`, or `agy`. That's the harness, and `af` reads the variables of that harness only.

**Without such a process, `af` doesn't send an agent,** even if variables of a harness are there. Everything that a harness starts inherits them. In the trial, commands that ran through the shared background server of Codex also carried another harness's variables, from the session that had started the server.

**In seven nested cases,** such as Claude Code in Codex, and three harnesses deep, the nearest process was always right. A fixed order of harnesses picks the wrong one.

- **An agent's command without its harness among the parents,** such as one in a terminal multiplexer that has detached from the agent, looks like the person's.
- **Windows:** a snapshot of the processes gives each one its parent. Windows can give a dead parent's ID to a new process, so `af` also compares the start times.

## Variables in the first version

The first version reads variables and no files:

| Attribute | Claude Code | Codex | agy |
| --- | --- | --- | --- |
| Harness | Nearest process | Nearest process | Nearest process |
| Version | `AI_AGENT` | `CODEX_VERSION` | `ANTIGRAVITY_LS_VERSION`, without `cli-` in front |
| Session, the root one | `CLAUDE_CODE_SESSION_ID` | `CODEX_SESSION_ID` | `ANTIGRAVITY_ROOT_CONVERSATION_ID` |
| Subagent | Left out | `CODEX_THREAD_ID`, if it isn't the session | `ANTIGRAVITY_CONVERSATION_ID`, if it isn't the session |
| Effort | `CLAUDE_EFFORT` | Later | Later |
| Surface | `CLAUDE_CODE_ENTRYPOINT` | Later | Later |

Each of these was right in every trial, and `CLAUDE_EFFORT` was also right in a subagent.

- **`AI_AGENT` holds the version inside a longer value,** such as `claude-code_2-1-346_agent`.
- **The first version leaves out Claude Code's subagent.** No variable identifies it. Only the session files can, by a comparison of command texts. That format is internal, the line can come seconds after the command has started, and one comparison picked the wrong agent. The request then has the root session, which is right.
- **The values have the form of the [commit trailers](../../engineering/guides/commit-identity.md):** the harness is `claude-code`, `codex`, or `antigravity`, with `:VERSION` if known.
- **`af` leaves out what a source doesn't give.** A failed detection doesn't make the command fail, and the first version has no reason to wait for anything.

## How firm the sources are

The vendor documents `CLAUDE_CODE_SESSION_ID` and `CLAUDE_EFFORT`. `AI_AGENT`, `CLAUDE_CODE_ENTRYPOINT`, and the variables of Codex and agy aren't in the vendors' pages that the trial read. Codex sets its own in its public source.

**A test compares them with each new release** of a harness that the operator installs. It has that harness run one `af` command, and fails if a value of the table is missing or has another form.

## Later: the session files

A later step reads what no variable gives, from the files that a harness keeps about its sessions:

| Harness | Values | Source |
| --- | --- | --- |
| Codex | Model and effort | The latest `turn_context` of the thread's rollout file |
| agy | Model and effort | The `model` of the conversation's transcript |
| Claude Code | Model of the main agent | The session's transcript. Its line can come late |

- **Codex's and agy's values were right in every trial.** Each vendor calls its format internal, or doesn't describe it.
- **Claude Code's model is the main agent's.** No variable says whether a subagent ran the command. Whether the later step leaves the model out while a subagent of the session runs still depends on a trial of how the files show that.
- **Models have the form of the trailers too.** Claude's gets `anthropic:` in front, and Codex's `openai:`. agy's gets what the trailers give it: the provider and model for a name in their table, and otherwise the whole name.
- **Reading has bounds.** Detection takes at most 50 ms. `af` reads no more than the last 256 KiB of a harness's file, and drops what it hasn't found in time.
- **These files belong to the harnesses and change without notice.** `af` reads only the fields that it knows. A changed file costs a detail, and the command runs as before.

## Trials before the build

Try the walk up the processes and the variables on Linux with Claude Code and Codex, and on Windows with all three harnesses, also under Git Bash. On Linux, agy was right in a container. The trial didn't cover Windows.

## One package detects agents

Today, `IsAgent` in `internal/platform/cli/output.go` and `internal/cmdutil/output.go` looks at `AI_AGENT`, `CLAUDECODE`, and `CODEX_THREAD_ID`. It picks an output format with it, and keeps agents from getting questions. A new package `internal/platform/agentdetect` takes its place, and `IsAgent` goes in the same change. Reading parent processes differs by system. That part belongs in the package for processes below `internal/driver`, or `osdrivers` in the [new layout](../0018-module-layout/index.md).

**Whether to ask a question still depends on the variables,** and not on the nearest process. An inherited variable at worst costs a person a question, while an agent that the walk misses would wait at one.

## The header

When `af` finds an agent, it sends one header, `Afakt-Agent`, on each request, with and without a sign-in. `afakt` sends it too, because it uses the same client.

```text
Afakt-Agent: harness=claude-code:2.1.358;session=0199c1a2-7b3e-7c11-9a4f-2f6d1e8b5c40;effort=high;surface=cli
```

- **Fields:** `harness`, `session`, `subagent`, `model`, `effort`, and `surface`, as `key=value` pairs with `;` between them, as in a trailer. Only `harness` is always there.
- **`session` is the root session,** and `subagent` is the agent's own ID, if it differs.
- **Limits:** a value has at most 128 visible characters of the American Standard Code for Information Interchange (ASCII), without `;` and `,`. The header has at most 1,024 bytes. `effort` is one of the trailer's words.
- **`af` drops a value that breaks a limit.** The request remains valid.
- **The server takes what it can read.** It skips a bad pair, an unknown or repeated key, and what's past the limit. A bad header never makes it refuse the request.

A standard header doesn't fit. `User-Agent` names the program that sends the request. [`baggage`](https://www.w3.org/TR/baggage/) travels on to further services, and libraries for tracing add to it and forward it.

## Storage on the server

| Place | Field | Holds |
| --- | --- | --- |
| The request's log line | `agent.harness`, `agent.session`, `agent.subagent`, `agent.model`, `agent.effort`, `agent.surface` | The claimed values |
| Audit record | [`afakt.claims`](../../engineering/architecture/audit/record.md#claims), one claim for each, with those names | `source_name` is `client`, without checks |
| Launch | `requesterClaims` | Those of the request that created it, or of the message that led to it. Lists and reports of runs can show them |
| Each of the three | `agent.session_hash` and `agent.subagent_hash` | See [below](#the-session-id) |

- **The person remains the actor.** A claim never goes into a field that the public schema defines, such as `actor.session` or `ai_agent`.
- **Readers see the session.** A record shows the person and the session, such as "the operator, through a Codex session (claimed)." Text that an agent sent doesn't look as if the person had typed it. A message to a run keeps the claims, also where commands show it.
- **A record without claims isn't proof.** An agent that `af` didn't detect looks like the person.
- **A claim doesn't give a right.** A request from a workload gets its launch and agent from the server's own records, as [RFC-0023](../0023-spiffe-identities/index.md) has it. What it claims about itself doesn't replace them, and its `source_name` is `guest`.

## The session ID

**The server keeps the real ID,** because only that finds a session on the computer. Beside it, the server keeps `sha-256-64:` and the first 16 hex digits of the ID's SHA-256, which is the form in a [commit trailer](../../engineering/guides/commit-identity.md#value-grammar). Public places such as commit messages have only the hash. To find the run behind a commit, search the launches and the audit log for that `session` or `subagent` hash.
