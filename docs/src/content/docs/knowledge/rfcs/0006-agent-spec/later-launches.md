---
type: RFC Page
title: Later launches of an agent
description: How an agent gets more work after its first launch, which choices a message can make, and what a new launch keeps. The first build has none of this.
x-afakt-id: 01mb05qqtdfv0ttg8w4csn35bs
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T06:10:00Z"
x-afakt-relations: {part-of: [index.md]}
tags: [agents, sessions]
sidebar: {label: Later launches, order: 7}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Later launches of an agent

In the first build, an agent has one launch. This page is the plan for more of them. It waits for a workspace that a new workload can take over, and for the trials below. Nothing in the first build has to change for it.

## Messages

`POST /api/v1/agents/{id}/messages` gives an agent more work. The body has a `prompt`, and may choose `harness`, `llm_profile`, `model`, `effort`, and `carry_over` for the launch. The answer is `202` with the ID of the message.

| Launch of the agent | Message |
| --- | --- |
| None open | Starts a new launch. Each choice that it leaves out comes from the spec, and not from the launch before |
| Open over the Agent Client Protocol (ACP), message without choices | The session owner passes it on in its turn. If the launch ends before that, the message starts the next one |
| Open over ACP with choices, or open and `headless` | `409 agent-busy` |

## Choices of a message

| Fixed with the agent | A message may choose | Recorded for each launch |
| --- | --- | --- |
| `mode`, `time_limit`, `harness_settings`, `workload`, and the list of profiles | `harness`, `llm_profile` from the list, `model`, `effort`, `carry_over` | Each of them, with the value that the launch ran with |

- **The spec gets `other_llm_profiles`,** with up to 7 more profiles that a message may pick (proposed). For each one, the harness of its provider has to express every restriction of the spec. An agent with `allowed_commands` can't list a profile of `agy`.
- **A message that changes `harness` needs an `llm_profile` for it.** The values of `model` and `effort` in the spec then don't count, because each harness has its own.
- **Rights only get narrower.** Tools, servers, and commands are those of the spec in each launch.
- **Another provider means a new workload,** and another account of the same provider does too.

## Home folder

**Each launch starts with a home folder that's new from the image.** Otherwise, an agent could leave a hook there for its next launch. The workspace and `/output` stay with the agent. What else a new launch keeps depends on `carry_over`, whose levels each include the one before:

| `carry_over` | What the new launch gets |
| --- | --- |
| `none` | A new start from the spec |
| `memory` | Also what the harness noted for itself |
| `session` | Also the conversation. It becomes the default, because a long task or one that lost its machine needs it |

At every level, settings, hooks, and servers come from the spec again, and restored files never replace them. The launch records what it got.

- **Another harness** gets nothing of the conversation or the memory.
- **A deletion** of the agent also deletes the files, which are only on the server.

The workload saves the files for `memory` and `session` to the server at the end of each turn, and puts them back at the next start. Losing the virtual machine then costs at most the turn that was running.

## Settings in the workspace

A launch can write `.claude/settings.json`, `.mcp.json`, or `.codex/config.toml` into the workspace. Claude Code and Codex start a program that such a file names, as a trial with their current versions showed. In the next launch, the harness would obey these files as if they came from the repository. With `repository_settings` as `text` or `none`, it ignores them. An agent that takes over the workspace of another one, such as a reviewer, has to use one of those.

## Trials

Two of these three have a first answer from earlier work, and none of them is settled yet by a trial in a workload with the image's versions of the harnesses.

| Trial | What's known |
| --- | --- |
| End the machine in the middle of a turn, for each harness. Load the conversation in a new one from the saved files | An earlier trial restored a whole home folder after a clean stop |
| Move a workspace with uncommitted changes to a new workload | Nothing yet |
| Plant settings in the workspace, and check each restriction in the second launch | The harnesses obey such files without a restriction |
