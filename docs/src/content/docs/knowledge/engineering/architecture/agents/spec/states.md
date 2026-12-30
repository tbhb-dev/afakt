---
type: Architecture
title: States of a launch
description: The states, outcomes, and reasons of an agent launch, and what the list of launches shows for each one.
x-afakt-id: 01mb031s7be8kv0v656tvkak1v
x-afakt-architecture-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-29T05:05:00Z"
tags: [afakt, architecture, agents, workloads]
sidebar: {label: States of a launch, order: 4}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# States of a launch

A launch has a `state`. Once it has ended, it also has an `outcome`, and most outcomes have a `reason`. This page is a planned design.

## States

| `state` | Meaning |
| --- | --- |
| `queued` | The harness doesn't run yet. `reason` says why, if it waits for something, such as the reason of its workload or `account-at-limit`. While a worker prepares or boots the workload, the launch is still `queued` |
| `running` | The harness runs |
| `stopping` | Somebody asked to stop it, and its end isn't known yet |
| `ended` | It has an outcome, which never changes |

**An open launch can have a reason too.** When the worker has been silent for a minute after its claim, `state` stays `queued`, `running`, or `stopping`, and `reason` is `worker-unreachable`. The server works this out when somebody reads the launch, and doesn't store it. It never starts a second copy. Only a person can [end such a workload](../../workloads/scheduling.md#commands-for-workers).

## Outcomes and reasons

| `outcome` | `reason` | When |
| --- | --- | --- |
| `succeeded` | None | Exit code 0, the output fits, there's an [answer](fields.md#the-result), and with Codex and `agy` the last turn is complete |
| `failed` | `harness-failed` | Another exit code, or a turn that failed |
| `failed` | `output-missing` | The harness ended without an error, and there's no answer |
| `failed` | `output-too-large` | The answer or the standard output went over its limit |
| `failed` | `output-incomplete` | A part of the stored output is missing, so nobody can tell whether there was an answer |
| `failed` | `patch-too-large` | The harness succeeded, and its [patch](../../workspaces/contents.md#the-patch-in-the-first-part) was over the limit. From [step 6](steps.md#steps) |
| `failed` | `patch-missing` | The harness succeeded in a launch with a `repository`, and no whole patch arrived. From step 6 |
| `failed` | `workspace-files-too-large` | The harness succeeded in a workspace without a repository, and [the archive of its files](../../workspaces/contents.md#the-archive-of-the-files) was over the limit. From [step 10](steps.md#steps) |
| `failed` | `workspace-files-missing` | The harness succeeded there, and no whole archive arrived. From step 10 |
| `failed` | A reason of a [failed output](../../workloads/input-output.md#output), such as `OutputInvalid` | The harness ended without an error, and the output folder failed |
| `failed` | `workload-not-started` | The harness never started |
| `failed` | `repository-unavailable` | The worker didn't get the commit from the server |
| `failed` | `repository-not-copied` | The workload couldn't check the commit out |
| `failed` | `invalid-launch` | The stored launch has a field that this afakt doesn't know |
| `failed` | `harness-refused-setting` | The adapter refused a value, before the first prompt |
| `failed` | `session-owner-lost` | The server's part of a session over the Agent Client Protocol (ACP) ended during a turn |
| `cancelled` | None | Somebody stopped it |
| `timed-out` | `time-limit` | The time limit ended before the harness did |
| `lost` | `exit-unknown` | Nobody knows how the harness ended |
| `lost` | `unconfirmed` | Somebody ended an unreachable workload, or removed its worker. Its virtual machine may still run |
| `refused` | `twin` | The project has another live launch with the same work key. This comes with work keys, which the first build doesn't have |
| `refused` | `no-worker-fits` | Somebody removed the last worker that fitted, after the creation |

**The outcome doesn't wait for the cleanup.** A launch ends once the server has its outcome. A worker may fail to confirm that the virtual machine is gone. The launch then keeps its real outcome, also if a person later ends that workload by force. The workload shows the [unfinished cleanup](../../workloads/scheduling.md#the-end-of-an-instance) and doesn't free its room.

Some reasons of today's launches go: `workload-not-removed`, `activity-not-started`, and those that start with `heartbeat-timeout-` or `execution-timeout-`. They belong to the one activity that runs a whole launch, which this design doesn't have.

## The list of launches

`GET /api/v1/agent-launches` lists the launches of all tasks and conversations, the newest first, and in pages. Each entry has these fields, and no prompt or output:

| Field | Value |
| --- | --- |
| `agentID`, `launchID` | The IDs |
| `harness`, `mode`, `llmProfile` | What this launch runs with |
| `worker`, `workloadID` | Empty until there is one |
| `createdAt`, `startedAt`, `endedAt` | Times in UTC. Each one is missing until it happens |
| `state`, `outcome`, `reason` | As above |
| `workerLastReportAt` | The last report of the worker that has the launch, missing before a claim |
