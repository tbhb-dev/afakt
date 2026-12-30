---
type: Architecture
title: Later launches of an agent
description: How an agent gets more work after its first launch, which choices a message can make, and what a new launch keeps. The first build has none of this.
x-afakt-id: 01mb05qqtdfv0ttg8w4csn35bs
x-afakt-architecture-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T06:10:00Z"
tags: [afakt, architecture, agents, sessions]
sidebar: {label: Later launches, order: 7}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Later launches of an agent

In the first build, an agent has one launch. This page is the plan for more of them. It waits for a workspace that a new workload can take over, and for the trials below. Nothing in the first build has to change for it.

## Messages

`POST /api/v1/agents/{id}/messages` gives an agent more work. The body has a `prompt`, and may choose `harness`, `llmProfile`, `model`, `effort`, and `continuationPolicy` for the launch. The answer is `202` with the ID of the message.

| Launch of the agent | Message |
| --- | --- |
| None open | Starts a new launch. Each choice that it leaves out comes from the spec, and not from the launch before |
| Open over the Agent Client Protocol (ACP), message without choices | The session owner passes it on in its turn. If the launch ends before that, the message starts the next one |
| Open over ACP with choices, or open and `headless` | `409 agent-busy` |

## Choices of a message

| Fixed with the agent | A message may choose | Recorded for each launch |
| --- | --- | --- |
| `mode`, `timeLimit`, `harnessSettings`, `workload`, and the list of profiles | `harness`, `llmProfile` from the list, `model`, `effort`, `continuationPolicy` | Each of them, with the value that the launch ran with |

- **The spec gets `otherLLMProfiles`,** with up to 7 more profiles that a message may pick (proposed). For each one, the harness of its provider has to express every restriction of the spec. An agent with `allowedCommands` can't list a profile of `agy`.
- **A message that changes `harness` needs an `llmProfile` for it.** The values of `model` and `effort` in the spec then don't count, because each harness has its own.
- **Rights only get narrower.** Tools, servers, and commands are those of the spec in each launch.
- **Another provider means a new workload,** another account of the same provider does too, and so does [another user or security level](../execution.md#the-agent-profile).

## Home folder

**Each launch starts with a home folder that's new from the image.** Otherwise, an agent could leave a hook there for its next launch. What a new launch keeps besides the workspace and `/output` depends on `continuationPolicy`, where `session` includes `memory`:

| `continuationPolicy` | What the new launch gets |
| --- | --- |
| `none` | A new start from the spec |
| `memory` | Also what the harness noted for itself |
| `session` | Also the conversation. It becomes the default, because a long task or one that lost its machine needs it |

- **Settings, hooks, and servers** come from the spec again at every level. Restored files never replace them.
- **With another harness,** a launch gets nothing of the conversation or the memory.
- **When does afakt save the files?** At the end of each turn, the workload sends them to the server. Losing the virtual machine then costs at most the turn that was running.
- **Only the server has them,** and it deletes them together with the agent. Each launch's record lists what it got back.

## Settings in the workspace

An agent can write `.claude/settings.json`, `.mcp.json`, or `.codex/config.toml` into the workspace. Does the next harness obey them? Yes: a trial with the current versions of Claude Code and Codex showed that they start a program that such a file names, as if it came from the repository.

With `repositorySettings` as `text` or `none`, the harness ignores these files. An agent that takes over the workspace of another one, such as a reviewer, has to use one of those.

## Trials

These trials run in a workload, with the harnesses of the image:

- **A lost machine.** For each harness, end the virtual machine in the middle of a turn, and load the conversation in a new one from nothing but the saved files. An earlier trial restored a whole home folder after a clean stop, which is easier.
- **A moved workspace.** Does a new workload see uncommitted changes?
- **Planted settings.** Have the first launch write settings into the workspace, and then check each restriction in the second launch.
