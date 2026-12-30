---
type: Index
title: Workflows of agents
description: The Temporal workflow that runs an agent launch, how it relates to the workflows of workloads, and what became of the earlier factory's workflows for runs and model accounts.
status: draft
updated: "2026-12-29"
tags: [afakt, agents, workflows, architecture]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Workflows of agents

The agents layer has one Temporal workflow of its own. It runs on the server, and uses the workflows of workloads to run the harness. Everything here is a proposal, and none of it has code yet.

| Workflow | One run takes care of | It ends when |
| --- | --- | --- |
| [Agent dispatcher](agent-dispatcher/index.md) | One launch of an agent | The server has its result |

[Agent execution](../execution.md) says what a launch is, and what each step means.

## Who starts what

| Start | Only starter | When |
| --- | --- | --- |
| Agent dispatcher | The API server, or `CreateAgent` in a calling workflow. The server also starts a missing one | A launch is `Queued`, or has no open workflow |
| [Workload dispatcher](../../workloads/workflows/workload-dispatcher/index.md) | The agent dispatcher, through `StartWorkload` | The launch has a spec |

## How they work

- **Calls only go down.** The agent dispatcher uses the same [operations for launchers](../../workloads/launchers.md#operations) as any other code on top of workloads, which don't know about agents.
- **The records decide.** A new run first reads the launch's row, with its state, binding, and stop mark.
- **Content stays out.** Prompts and outputs go through workflows only as references.
- **It runs in the server.** An `afakt-worker` never serves it.

## Pauses, stops, and cancellation

To stop an agent, afakt marks the row of its launch. If somebody cancels a calling workflow, its code stops the agent this way and then waits. The [page of the workflow](agent-dispatcher/faults.md#stop-cancellation-restarts-and-upgrades) has each case.

## Time limits

| Kind of step | One try | Total for the tries |
| --- | --- | --- |
| An activity that uses only the server's database | 10 seconds | 1 minute |
| A wait for the workload or an account | 24 hours, with a heartbeat | None |
| The harness | The launch's time limit, from the claim | None |

The numbers are proposals.

## Common faults

The [page of the workflow](agent-dispatcher/faults.md#faults) has its faults. The workload's own faults are on the pages of [its workflows](../../workloads/workflows/index.md).

## Earlier workflows

An earlier design of this factory had more workflows, and so did the first design of afakt.

| Earlier workflow | Now |
| --- | --- |
| `run` | The agent dispatcher, the [workload dispatcher](../../workloads/workflows/workload-dispatcher/index.md), and the [workload runner](../../workloads/workflows/workload-runner/index.md) |
| `account` | Only a part. The agent dispatcher waits or switches when an account is at its limit. It isn't a workflow |
| Agent launcher, on the worker | The agent dispatcher and the [workload runner](../../workloads/workflows/workload-runner/index.md). Its last step ended the access to the gateway, and `StoreResult` does that now |
| Session, one for each conversation | Later. The [session owner](../execution.md#sessions-and-agent-start) passes on the messages and writes the transcript. Whether a workflow keeps the waiting ones is up to the design of sessions |

### Parts that come later

| Part of the earlier workflows | Until then |
| --- | --- |
| A turn to repair an invalid final message | The caller sends a conversation a message, or creates another task, if it wants another try |
| Room on a model account that each run reserves, bands before the limit, and an alarm for a meter that stops reporting | afakt reacts to the limit that the provider reports. With launches in parallel, this can be too late |
| `CapacityProbe`, a scheduled workflow that asks each provider how close an account is to its limit | The same |
| The archive of a session's transcript, on a schedule and at the end of the session | The transcript stays in its stream, up to the stream's limit. [Archives belong to the session](../execution.md#sessions-and-agent-start) |
| `KBEmbed`, which prepares a knowledge base for searches by meaning when its main branch changes | An agent searches the pages by their words |
| Blocking an account by hand, and an LLM profile that somebody removes while launches wait | The design of accounts has to decide this |

### Parts without a counterpart

| Part of the earlier workflows | Why the design leaves it out |
| --- | --- |
| Ordered command steps instead of a harness | A plain workload runs commands without an agent |
