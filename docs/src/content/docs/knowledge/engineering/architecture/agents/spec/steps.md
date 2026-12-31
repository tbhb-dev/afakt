---
type: Architecture
title: The order of work
description: The steps that build the first stage of the design, and the trials that each restriction needs before afakt accepts it.
x-afakt-id: 01mb031s5jft1t0ypb5v57ctr5
x-afakt-architecture-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-29T05:05:00Z"
tags: [afakt, architecture, agents]
sidebar: {label: Order of work, order: 5}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# The order of work

## Steps

Each step is one or more pull requests of at most 400 added lines of code. The first three stay on today's route for launches and have no `files` yet. They pass `--settings` and `--mcp-config` to Claude Code as JSON in the argument, and keep `--ignore-user-config` for Codex.

| Step | What it adds | Waits for |
| --- | --- | --- |
| 1 | `model` and `effort` for headless Claude Code and Codex. The workflow on the worker [refuses a field that it doesn't know](fields.md#refused-requests), before the harness starts. A test sends an unknown field through the workflow. Every worker needs this version before a server sends the new fields | Nothing |
| 2 | [`af agent check-command`](allowed-commands.md) | Nothing |
| 3 | `allowedCommands` for headless Claude Code and Codex. Trials 1 and 2 are its tests | Steps 1 and 2 |
| 4 | The [routes for tasks](../tasks-and-conversations.md#routes), the lists of launches, the tables for agents and launches, the states, [the result](fields.md#the-result), and `spec.workload.template`. The server runs the agent dispatcher and the worker claims from reports. The old routes go | [The split](../../workloads/scheduling.md#the-split). Placement and `workerSelector` follow |
| 5 | `files` of a workload. `instructions`, `deniedTools`, and `repositorySettings` for headless Claude Code and Codex, and the Codex allowlist for Model Context Protocol (MCP) servers. Claude Code's JSON moves into files, Codex loses `--ignore-user-config`, and the tests of step 3 run again, because that changes what Codex loads | Step 4, and trials 3 to 5 |
| 6 | The change of the workspace in the result, as a patch against the start commit. From here on, builds can run. It's the last pull request of [the first part of workspaces](../../workspaces/contents.md#the-first-part) | Step 4, and the patch in the workloads layer |
| 7 | `instructions` for headless `agy`. Its adapter with `model` and `effort` is on `main`, and [trial 6](#trials) has run | Step 5 |
| 8 | `mode: ACP` for the Agent Client Protocol (ACP), and then the default. The settings that the trials for ACP show | The ACP design of [agent execution](../execution.md#sessions-and-agent-start) |
| 9 | [More than one launch for an agent](later-launches.md) | New instances of a workload |
| 10 | The files of a workspace without a repository in the result, as an archive. It comes [after the first part of workspaces](../../workspaces/contents.md#a-workspace-without-a-repository) | Step 6, and the archive in the workloads layer |

`mcpServers` with names comes with the gateway.

## Trials

Trials in a workload show which restrictions afakt can accept for each harness and mode. [Trials 1 and 2](allowed-commands.md#the-hooks-call) ran headless in containers on x86-64 Linux, and then in workloads on an `arm64` Mac. Claude Code 2.1.352 and Codex 0.180.0 refused commands outside the list even with hooks and settings in the repository. The same held for subagents and background commands.

afakt repeats the test when it updates the harness. **It plants the files twice:** in the commit of the repository, and during the launch with the harness's own tool for edits.

| # | Trial | Decides |
| --- | --- | --- |
| 1 | A hook that takes longer than its limit, or answers with unreadable output. For Claude Code and for Codex | Whether `allowedCommands` holds. If a command runs, the check has to end itself first |
| 2 | `allowedCommands` with planted instructions, skills, hooks, settings, and MCP servers, headless | Step 3. It includes a hook that the agent writes into its home folder during the launch |
| 3 | `deniedTools`, both names, headless, with settings in the repository that turn the tools on again | `deniedTools` for Claude Code and Codex |
| 4 | `repositorySettings` with `Text` and `None`, with the planted files of trial 2, headless | Both values for Claude Code and Codex, and whether Codex still loads skills |
| 5 | The Codex allowlist against a planted stdio server, in headless mode, and through the protocol | Whether the server process starts at all. Also whether the hook works from `requirements.toml` without the bypass |
| 6 | Headless `agy`, with a prompt of 200 KiB on its input. Also its events for a complete turn and for a failed one. It ran on 2026-12-29 with `agy` 1.6.5 on x86-64 Linux, outside a workload. Prompts of 186,000 and 190,000 bytes came back whole, and one of 202,533 bytes lost 10,946 | The limit of `prompt`, now 184 KiB, and [how afakt reads the answer](rendering.md#the-answer) |
| 7 | Over ACP, for each harness: `model`, `effort`, and `instructions` | The ACP columns |
| 8 | Over ACP: each restriction | What ACP accepts |
| 9 | `agy`: deny rules for web tools. Also a switch for subagents and one for the repository's files | Whether `agy` gets any restriction |
