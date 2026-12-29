---
type: RFC Page
title: The order of work
description: The steps that build the first stage of the design, and the trials that each restriction needs before afakt accepts it.
x-afakt-id: 01mb031s5jft1t0ypb5v57ctr5
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-29T05:05:00Z"
x-afakt-relations: {part-of: [index.md]}
tags: [agents]
sidebar: {label: Order of work, order: 4}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# The order of work

## Steps

Each step is one or more pull requests of at most 400 added lines of code. The first three stay on today's route for launches and have no `files` yet. They pass `--settings` and `--mcp-config` to Claude Code as JSON in the argument, and keep `--ignore-user-config` for Codex.

| Step | What it adds | Waits for |
| --- | --- | --- |
| 1 | `model` and `effort` for headless Claude Code and Codex. A worker refuses a launch with a field that it doesn't know | Nothing |
| 2 | `af agent check-command` | Nothing |
| 3 | `allowed_commands` for headless Claude Code and Codex, with its test of the real programs | Steps 1 and 2 |
| 4 | `POST /agents`, stop, the lists of launches, the tables for agents and launches, the states, and the embedded `workload`. The old routes go. Messages follow once a first launch works | It's the last part of [the split](../../engineering/architecture/workloads/scheduling.md#the-split). The step after that brings `worker_selector` and drops `worker` |
| 5 | `files` of a workload and the new home disk. `instructions`, `denied_tools`, and `repository_settings` for headless Claude Code and Codex, and the Codex allowlist for Model Context Protocol (MCP) servers. Claude Code's JSON moves into files, Codex loses `--ignore-user-config`, and the test of step 3 runs again, because that changes what Codex loads | Step 4, and the trials for them |
| 6 | The adapter for `agy` in headless mode, with `model`, `effort`, and `instructions` | Step 5 |
| 7 | `mode: acp` for the Agent Client Protocol (ACP), and then the default. The settings that the trials for ACP show | The ACP design of [agent execution](../../engineering/architecture/agents/execution.md#sessions-and-agent-start) |

`mcp_servers` with names comes with the gateway.

## Trials

Each trial runs the harness of the image in a workload. A restriction's trial stays as a test that runs for each new version.

| # | Trial | Decides |
| --- | --- | --- |
| 1 | A hook that takes longer than its limit, or answers with unreadable output. For Claude Code and for Codex | Whether `allowed_commands` holds. If a command runs, the check has to end itself first |
| 2 | `allowed_commands` with planted hooks and settings in the repository, headless | Step 3 |
| 3 | `denied_tools`, both names, headless | `denied_tools` for Claude Code and Codex |
| 4 | `repository_settings: none` with planted instructions, hooks, and skills in the repository, headless | `none` for Claude Code and Codex, and what Codex still loads |
| 5 | The Codex allowlist against a planted stdio server, in headless mode, and through the protocol | Whether the server process starts at all |
| 6 | Headless `agy`: a prompt on its input, and one of 200 KiB | The limit of `prompt` |
| 7 | Over ACP, for each harness: `model`, `effort`, and `instructions` | The ACP columns |
| 8 | Over ACP: each restriction | What ACP accepts |
| 9 | `agy`: deny rules for web tools. Also a switch for subagents and one for the repository's files | Whether `agy` gets any restriction |
