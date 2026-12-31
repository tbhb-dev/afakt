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

In the first build, an agent has one launch. This page is the plan for more of them. It waits for new instances of a workload, and for the trials below. Nothing in the first build has to change for it.

## Messages

`POST /api/v1/agent-conversations/{id}/messages` gives a [conversation](../tasks-and-conversations.md) more work. The body has a `text`, and may set `root`. A task takes no messages.

| Launch of the conversation | Message |
| --- | --- |
| None open | Starts a new launch |
| Open over the Agent Client Protocol (ACP) | The session owner passes it on in its turn. If the launch ends before that, the message starts the next one |
| Open and `Headless` | It waits in the queue for the next launch |

A crash and a provider's limit [start launches too](../tasks-and-conversations.md#after-a-crash).

## Choices of a message

**A message chooses only [root](../tasks-and-conversations.md#root).** If it differs from the running launch in that, it waits for the end of the turn and gets a new instance.

The harness, the accounts, the model, and the effort change with the [conversation's profile](../tasks-and-conversations.md#changes-of-a-conversations-profile). Such a change can also add rights or take them away. Another account, or [another user or security level](../execution.md#the-agent-profile), needs a new instance of the same workload.

## Home folder

**The home folder stays with the workload,** from one instance to the next. At each boot, afakt [takes its own files fresh](../../workloads/kept-files.md#files-that-a-boot-takes-fresh), so settings, hooks, and servers of the spec replace older ones. Everything else that an earlier launch left there stays. That includes a hook of its own. [Restrictions inside the guest](../../workloads/kept-files.md#restrictions-inside-the-guest) are guidance for that reason.

[The continuation policy](../tasks-and-conversations.md#continuation-policy) says what a new launch knows about the ones before it.

## Settings in the workspace

An agent can write `.claude/settings.json`, `.mcp.json`, or `.codex/config.toml` into the workspace. Does the next harness obey them? Yes: a trial with the current versions of Claude Code and Codex showed that they start a program that such a file names, as if it came from the repository.

With `repositorySettings` as `Text` or `None`, the harness ignores these files. An agent whose workload gets a copy of another one's workspace [from a snapshot](../../workloads/snapshots.md#starting-from-one), such as a reviewer with the maker's, has to use one of those.

## Trials

These trials run in a workload, with the harnesses of the image. The [instance trials](../../workloads/instance-trials.md) cover a lost machine in the middle of a turn.

- **A workspace from a snapshot.** Does a new workload see uncommitted changes?
- **Planted settings.** Have the first launch write settings into the workspace, and then check each restriction in the second launch.
