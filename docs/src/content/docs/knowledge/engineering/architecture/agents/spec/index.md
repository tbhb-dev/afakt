---
type: Architecture
title: The agent spec and how afakt renders it
description: A caller sends one spec for an agent, with the harness, the model, and its limits. afakt renders it for Claude Code, Codex, or Antigravity, and refuses what a harness can't express.
x-afakt-id: 01mb073z1jfrcvcqby696d49zh
x-afakt-architecture-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-29T05:05:00Z"
tags: [afakt, architecture, agents, workloads, sessions]
sidebar: {label: Overview, order: 0}
x-afakt-relations:
  describes:
    - ../../../../../../../requirements/server/unshown-restriction.yaml
    - ../../../../../../../requirements/server/later-launch-keeps-restrictions.yaml
    - ../../../../../../../requirements/worker/fresh-harness-files.yaml
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# The agent spec and how afakt renders it

This page describes a plan.

A caller creates an [agent task or conversation](../tasks-and-conversations.md), with one [agent spec](../../../../terms/agent-spec.md) of type `AgentProfileSpec` in `spec.agent.spec`, or the name of a profile. It has fields for the harness, its mode, the model, the accounts, and the harness's settings. The work and the workload spec stand beside it, as a Kubernetes Job contains the template of its pod. afakt creates the launch. The server turns the spec into a command, files, and requests for the harness. If a harness can't express a restriction, you get an error with the name of the field, and no task. A *harness* is the vendor's program that runs a coding agent, such as Claude Code, Codex, or Antigravity (`agy`).

## Problem

A launch today takes a worker, a harness, a profile, an image, a prompt, and a time limit. Nobody can choose a model or an effort. There's also no way to limit commands or to add instructions. A review runs with the same tools as a build. Harnesses also differ in what they can express, and a setting that a harness ignores looks the same as one that works.

## Main points

- **One object.** Callers create a task, and afakt gives it a launch. In the first build, that's one for each task. See [Spec and routes](fields.md) and [States of a launch](states.md).
- **Settings without a harness's words.** `instructions`, `allowedCommands`, `deniedTools`, `mcpServers`, and `repositorySettings`. The first build has no way to pass a harness's own settings file.
- **Refuse, don't drop.** A restriction works for a harness and mode only after a test of the real program showed it. See [Rendering](rendering.md), with its table for every harness and mode, and [Examples](example.md).
- **No altered harness.** afakt uses its options, settings, and hooks, and never changes its program or its traffic to the provider.
- **An answer as the result.** The first build is for reviews, audits, and plans. Builds follow with the patch.

The [order of work](steps.md) has the steps and the trials, and [Alternatives](alternatives.md) has what this design takes over, changes, and drops.

## Later stages

Each of these needs its own trial before anybody builds it. None is part of the first build.

### More than one launch for an agent

[Later launches](later-launches.md) has the messages that give a conversation more work, and what a new launch keeps of the one before.

### Root and the security level

The first build has no field for root or the security level, and runs each agent without root, until [a choice for each launch](../execution.md#the-agent-profile) comes.

### Skills

The plan is that a spec names stored folders of skills, which afakt writes into the home folder. It's open whether a list of commands still covers everything in Claude Code then, because skills in the home folder need the setting source `user`. A trial has to show that each harness finds them, and that a hook still checks their commands.

### Hooks of the caller

The plan is that a spec can also add hooks. A trial has to show, for each harness, that a hook that fails blocks the action. In `agy`, it doesn't today.

### A workspace that a review can't edit

`allowedCommands` doesn't make a review read-only, because the harness can still edit files. Later, a launch can mount `/workspace` read-only, with the [output folder](../../workloads/input-output.md#the-folders) still open. Before that, each harness has to finish a review in such a trial. Until then, the prompt of a review says not to edit files.

### Other parts of the older design

These parts come later too, in no order yet:

| Part | What it needs first |
| --- | --- |
| A limit of turns or of money | A way to count both for every harness, because only some have a limit of their own. Until then, the time limit works for all |
| A catalog of profiles | Callers that share settings. A named [`AgentProfile`](../tasks-and-conversations.md#names-below-the-types) is a whole spec, which a task or conversation uses unchanged |
| A harness's own settings in the spec | A check that such a file doesn't widen the rights of the agent |
| More network ports for an agent | A field in the spec that can only pick from what the server's policy allows. Until then, an agent has the ports that every workload has |
| Plugins | The answers for skills and hooks, because a plugin can bring both |
| A turn that repairs an invalid final message | A way to say what's valid. A [`resultsSchema`](../../workloads/input-output.md#output) covers `results.json`, and not the message |
| A share of an account's limit that each run reserves | The use of each account, measured over time |

A second copy of a workload whose worker is silent belongs to [scheduling](../../workloads/scheduling.md), and comes later as well.

## What changes

| Now | Then |
| --- | --- |
| `POST /api/v1/agent-launch-requests` and one launch for each call | [Routes for tasks and conversations](../tasks-and-conversations.md#routes), with launches below them |
| The caller picks the worker | First `worker` in the template, and with the scheduler `workerSelector`. See [the order of work](../../workloads/scheduling.md#order-of-work) |
| No choice of model, effort, commands, or tools | The fields of this design |
| A review and a build run with the same settings | A spec narrows each one |

New draft requirements cover [restrictions without a test](../../../../../../../requirements/server/unshown-restriction.yaml), [restrictions of later launches](../../../../../../../requirements/server/later-launch-keeps-restrictions.yaml), and [the files at each start](../../../../../../../requirements/worker/fresh-harness-files.yaml).
