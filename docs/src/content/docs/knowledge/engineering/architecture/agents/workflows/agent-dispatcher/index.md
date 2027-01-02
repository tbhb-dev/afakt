---
type: Architecture
title: Agent dispatcher
description: The workflow in the server that takes one agent launch from queued to its stored result, with its states and the switch to another account.
x-afakt-id: 01mb02p8w2f40rfv7vty8mp28h
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-29T04:59:00Z"
tags: [afakt, agents, workflows, architecture]
sidebar: {label: Overview, order: 0}
x-afakt-relations:
  describes:
    - ../../../../../../../../requirements/server/drafts-in-result.yaml
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Agent dispatcher

The [agent dispatcher](../../../../../terms/agent-dispatcher.md) takes one launch of an agent from `Queued` to a stored result. Before the run, it checks the launch and has a workload made for it. Once that has ended, it reads the output. None of this is on `main` yet.

| | |
| --- | --- |
| Started by | The server after it records a launch. A [message for a conversation](../../execution.md#more-work-for-an-agent) without an open launch can create one. The server also starts a missing dispatcher |
| ID | `agent-launch/LAUNCH`, with the ID of the launch. At most one is open. The reuse policy is `ALLOW_DUPLICATE_FAILED_ONLY` (proposed) |
| Task queue | The one of the server's own Temporal worker |
| Input | The ID of the launch (proposed). The prompt and the files are [references](../../../workloads/launchers.md#content-stays-out-of-workflows) |
| Result | The IDs of the agent and the launch, the outcome with its reason, and references to the patch or the archive of the files, and to the output |

The API server or `CreateAgent` creates the agent and its launch before the agent dispatcher starts. A task's caller reads the result after this workflow ends. In a conversation, this workflow can go on for the next message, so callers don't wait for its end. With [`Wait` or `Send`](../../execution.md#agents-in-a-workflow), they read [the output of their message](../../../../../../../../requirements/server/drafts-in-result.yaml) at the end of its turn. [From the agent to the result](../../execution.md#from-the-agent-to-the-result) has all steps. This page has the workflow's part.

These pages have the rest:

- [Activities](activities.md)
- [Faults](faults.md)

## States

![The agent dispatcher starts in checking. From there, an account at its limit leads to account-wait, and a reset leads back to checking. Once the checks pass, the launch goes through preparing and binding to queued. It's running while the harness runs. Whenever the instance ends, queued or running leads to collecting, also after a stop, and collecting leads to finished. For another account, queued leads to switching, and from there back to binding. If a worker has claimed the workload already, switching leads back to queued. After a stop, it leads to collecting. A hold leaves the launch in queued. Before queued, a stop or a refusal leads straight to finished. A dashed line leads from finished to a box with the faults that can be behind it, such as an incomplete result.](./states.d2)

A state here is a step of the workflow. The launch's row has only `Queued`, `Running`, and the end with its outcome.

| State | Launch | When | To | What the agent dispatcher does |
| --- | --- | --- | --- | --- |
| `checking` | `Queued` | The work key and an account are fine | `preparing` | Checks both |
| `checking` | `Queued` | A live launch has the same work key | finished | Stores `Refused` with the reason `Twin`. [A second launch for the same work](faults.md#faults) can end the workflow here |
| `checking` or `preparing` | `Queued` | The [account is at its limit](../../execution.md#an-account-at-its-limit) | `account-wait` | Waits for the reset |
| `account-wait` | `Queued` | The limit has reset | `checking` | Checks again |
| `preparing` | `Queued` | The spec is ready | `binding` | Picks an account, and writes the spec. The project's files come from [`workspace`](../../../workspaces/volume.md#sources) in the template |
| `binding` | `Queued` | The launch is bound and released | `queued` | Writes the binding number, starts the workload on hold, binds, and releases |
| `queued` | `Queued` | The harness runs | `running` | Marks the launch as `Running`. A launch over the Agent Client Protocol (ACP) gets its session owner |
| `queued` | `Queued` | The account reaches its limit, another one on the list is free, and the task or conversation didn't ask for one | `switching` | Gets that from `AwaitAccount` |
| `switching` | `Queued` | The old instance has ended, and nothing of it has run | `binding` | Goes through the [steps of a switch](#a-switch-to-another-account) |
| `switching` | `Queued` | The hold fails with `AlreadyStarted` | `queued` | Leaves the workload alone, because a worker has it |
| `switching` | `Queued` | A stop | `collecting` | Waits for the end of the old instance, and doesn't start another |
| `queued` | `Queued` | The account reaches its limit, and no other one is free | `queued` | Nothing. The agents layer in the server sets the hold, and releases it after the reset. The dispatcher only reads the result (proposed) |
| `queued` | `Queued` | The instance ends before the harness runs, as for a guest that doesn't boot | `collecting` | `WaitRunning` returns `false`, and `Wait` has the end with its reason. The launch is never `Running`, and ends with that reason |
| `running` | `Running` | The instance ends, including after a cancellation or interruption | `collecting` | Waits in `Wait` |
| `collecting` | `Queued` or `Running`, then ended | The server has the result | finished | Reads the output, and the state of the [output folder](../../../workloads/input-output.md#for-agents). After that, it ends the access to the gateway and stores one outcome. [An incomplete result](../../../../faults/agent-result-incomplete.md) or [a failed output](faults.md#faults) can end the workflow here |
| Any before `queued` | ended | A stop, or a refusal | finished | Stops a held workload, and stores `Cancelled` or `Refused` |

A launch ends as `Succeeded`, `Failed`, `Cancelled`, `TimedOut`, `Lost`, or `Refused`. To decide, the workflow reads [the end of the instance](../../../workloads/scheduling.md#the-end-of-an-instance) and the output.

### A switch to another account

[An instance has one account](../../execution.md#an-account-at-its-limit), so another account needs another instance of the same workload. Only one of the two may ever run. This has five steps (proposed):

1. **Hold.** The dispatcher sets a hold on the old instance. If a worker has claimed it in the meantime, the hold fails with `AlreadyStarted`, and the launch stays with its account.
2. **Note the switch.** It writes the new LLM profile into the launch's row as the next one. From here on, the end of the old instance isn't the end of the launch.
3. **Stop.** It stops the old instance, and waits.
4. **Unbind.** One transaction removes the old binding and raises the binding number. The next profile becomes the current one. With a stop mark, the transaction fails, and the launch ends as `Cancelled`.
5. **Start again.** The dispatcher goes on in `binding`, and asks for a new instance with the new number.

A new dispatcher that finds a next profile in the row goes on with step 3. Without one, it can't take the end of a stopped instance for a switch.
