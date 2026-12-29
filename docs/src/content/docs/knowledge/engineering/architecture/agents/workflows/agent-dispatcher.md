---
type: Architecture
title: Agent dispatcher
description: The workflow in the server that takes one agent launch from queued to its stored result, with its states, activities, what a stop or a restart does, its faults, and its tests.
x-afakt-id: 01mb02p8w2f40rfv7vty8mp28h
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-29T04:59:00Z"
tags: [afakt, agents, workflows, architecture]
sidebar: {label: Agent dispatcher, order: 1}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Agent dispatcher

The [agent dispatcher](../../../../terms/agent-dispatcher.md) takes one launch of an agent from `queued` to a stored result. On the way, it checks the launch and has a workload made for it. After the run, it reads the output. None of this is on `main` yet.

| | |
| --- | --- |
| Started by | The API server, or `CreateAgent` in a calling workflow, as a child with `ABANDON`. A [message for an agent](../execution.md#more-work-for-an-agent) without an open launch starts one too. The server also starts a missing one |
| ID | `agent-launch/LAUNCH`, with the ID of the launch. At most one is open. The reuse policy is `ALLOW_DUPLICATE_FAILED_ONLY` (proposed) |
| Task queue | The one of the server's own Temporal worker |
| Input | The ID of the launch (proposed). The prompt and the files are [references](../../workloads/launchers.md#content-stays-out-of-workflows) |
| Result | The IDs of the agent and the launch, the outcome with its reason, and references to the patch and the drafts |

The API server or `CreateAgent` creates the agent and its launch before the agent dispatcher starts, and the caller reads the result after it ends. [From the agent to the result](../execution.md#from-the-agent-to-the-result) has all steps. This page has the workflow's part.

## States

![The agent dispatcher starts in checking. From there, an account at its limit leads to account-wait, and a reset leads back to checking. Once the checks pass, the launch goes through preparing and binding to queued. It's running while the harness runs. Whenever the start ends, queued or running leads to collecting, also after a stop, and collecting leads to finished. For another account, queued leads to switching, and from there back to binding. If a worker has claimed the workload already, switching leads back to queued. After a stop, it leads to collecting. A hold leaves the launch in queued. Before queued, a stop or a refusal leads straight to finished.](./agent-dispatcher.d2)

A state here is a step of the workflow. The launch's row has only `queued`, `running`, and the end with its outcome.

| State | Launch | When | To | What the agent dispatcher does |
| --- | --- | --- | --- | --- |
| `checking` | `queued` | The work key and the account are fine | `preparing` | Checks both |
| `checking` | `queued` | A live launch has the same work key | finished | Stores `refused` with the reason `twin` |
| `checking` or `preparing` | `queued` | The [account is at its limit](../execution.md#an-account-at-its-limit) | `account-wait` | Waits for the reset |
| `account-wait` | `queued` | The limit has reset | `checking` | Checks again |
| `preparing` | `queued` | The workspace and the spec are ready | `binding` | Gets a workspace, and writes the spec. In [the split](../../workloads/scheduling.md#the-split), the spec has the folder and the commit of the repository instead |
| `binding` | `queued` | The launch is bound and released | `queued` | Writes the binding number, starts the workload on hold, binds, and releases |
| `queued` | `queued` | The harness runs | `running` | Marks the launch as `running`. A launch over the Agent Client Protocol (ACP) gets its session owner |
| `queued` | `queued` | The account reaches its limit, and another one on the list is free | `switching` | Gets that from `AwaitAccount` |
| `switching` | `queued` | The old start has ended, and nothing of it has run | `binding` | Goes through the [steps of a switch](#a-switch-to-another-account) |
| `switching` | `queued` | The hold fails with `already-started` | `queued` | Leaves the workload alone, because a worker has it |
| `switching` | `queued` | A stop | `collecting` | Waits for the end of the old start, and doesn't start another |
| `queued` | `queued` | The account reaches its limit, and no other one is free | `queued` | Nothing. The agents layer in the server sets the hold, and releases it after the reset. The dispatcher only reads the result (proposed) |
| `queued` | `queued` | The start ends before the harness runs, as for a guest that doesn't boot | `collecting` | `WaitRunning` returns `false`, and `Wait` has the end with its reason. The launch is never `running`, and ends with that reason |
| `running` | `running` | The workload ends, also after a stop | `collecting` | Waits in `Wait` |
| `collecting` | `queued` or `running`, then ended | The server has the result | finished | Reads the output and checks the drafts. After that, it ends the access to the gateway and stores one outcome |
| Any before `queued` | ended | A stop, or a refusal | finished | Stops a held workload, and stores `cancelled` or `refused` |

A launch ends as `succeeded`, `failed`, `cancelled`, `timed-out`, `lost`, or `refused`. To decide, the workflow reads [the end of the workload](../../workloads/scheduling.md#the-end-of-a-start) and the output.

### A switch to another account

The [LLM profile of a workload is final](../execution.md#an-account-at-its-limit), so another account needs another workload. Only one of the two may ever run. The proposed way there has five steps, and a dispatcher that fails between two of them can go on later:

1. **Hold.** The dispatcher sets a hold on the old start. If a worker has claimed that start in the meantime, the hold fails with `already-started`, and the launch stays with its account.
2. **Note the switch.** It writes the new LLM profile into the launch's row as the next one. From here on, the end of the old start isn't the end of the launch.
3. **Stop.** The dispatcher stops the old start and waits for its end.
4. **Unbind.** One transaction removes the old binding and raises the binding number. The next profile becomes the current one. With a stop mark, the transaction fails, and the launch ends as `cancelled`.
5. **Start again.** The dispatcher goes on in `binding`, with the new number.

A new dispatcher that finds a next profile in the row goes on with step 3. Without one, it can't take the end of a stopped start for a switch.

## Activities

`StartWorkload`, `Release`, `WaitRunning`, and `Wait` are [calls for launchers](../../workloads/launchers.md#start-a-workload-and-wait-for-it) from the workloads layer. Other names in the table are proposals.

| Activity | What it does | If it runs twice |
| --- | --- | --- |
| `CheckLaunch` (proposed) | Looks for a twin and an account at its limit | It only reads |
| `AwaitAccount` (proposed) | Waits for a change of the launch's account: a reset, or a limit while another account is free | It reads the account again |
| `PrepareWorkspace` (proposed) | Gets the workspace for the commit | It finds the one that an earlier try made |
| `WriteBindingNumber` (proposed) | Writes the number before the creation | It finds the number |
| `StartWorkload` | Creates the workload on hold, and starts the workload dispatcher as a child | The launch ID and the number are the key, so it finds the same start. It also returns the IDs if the server has already started the dispatcher |
| `BindLaunch` (proposed) | Writes the workload and the start in one transaction, unless a stop is there | It finds the binding |
| `HoldForSwitch` (proposed) | Sets the hold, and notes the next profile | It finds the note |
| `StopForSwitch` (proposed) | Stops the old start | It's stopped already |
| `Unbind` (proposed) | Removes the old binding and raises the number, in one transaction | It doesn't find a next profile, and leaves the row alone |
| `Release` | Lifts the hold | An old release can't lift a newer hold |
| `WaitRunning` | Waits until the row has the time of `running`, or the start has ended without it | It reads the row again |
| `MarkRunning` (proposed) | Changes the launch to `running`, and sends the event | The guarded update fails |
| `Wait` | Returns the end of the start | It reads the end again |
| `CollectResult` (proposed) | Runs the harness's adapter on the stored output, and checks drafts | The same input gives the same result |
| `StoreResult` (proposed) | Stores the result and ends the access, with the event | The launch has ended already, so nothing changes |

Every number in this table is a proposal.

| Kind of activity | Longest try | Heartbeat | Tries |
| --- | --- | --- | --- |
| Database only | 10 seconds | None | 1 minute in all |
| `PrepareWorkspace` | 30 minutes | Every 10 seconds, timeout 1 minute | 3 |
| `CollectResult` | 10 minutes | Every 10 seconds, timeout 1 minute | 3 |
| `StoreResult` | 30 seconds | None | 1 minute in all, then one try at a time, as for work [that has to finish](../../fdir/workflows.md#after-the-last-try) |
| `AwaitAccount`, `WaitRunning`, `Wait` | 24 hours, after which the next try goes on | Every 10 seconds, timeout 1 minute | No limit |

**The waits have no limit on their tries or their total time** (proposed), as the [exception for waits](../../fdir/workflows.md#the-rules-in-a-workflow) allows. The launch's `time_limit` counts only from the claim, as the workload's `active_deadline`.

**After the last try, the dispatcher first stops what it started** (proposed). The one exception is a harness that runs already:

| Activity | After its last try |
| --- | --- |
| `MarkRunning` | The dispatcher goes on to `Wait`. The launch shows as `queued` until it ends |
| Any other that has a start | The dispatcher stops the start with one try at a time, and waits for its end. The launch then ends as `failed` with the fault's name |
| One without a start | The launch ends as `failed` with the fault's name |

Whoever waits for the launch gets an answer in each case.

## Stop, cancellation, restarts, and upgrades

| What happens | What the agent dispatcher does |
| --- | --- |
| A stop of the agent | The stop is a mark in the launch's row, which each step checks. For a bound launch, whoever sets the mark also stops the start right away, since the dispatcher is busy waiting for its end. After that end, it collects what's there, and stores `cancelled` |
| A stop during a wait without a start, as for an account | The design doesn't say how the wait learns of it. The wait reads the mark with each heartbeat (proposed) |
| Somebody cancels a calling workflow | Its code stops the agent and waits for the end. `CreateAgent` also has to start the child in a context that the cancellation doesn't affect. `ABANDON` covers only the end of a parent (proposed) |
| Somebody cancels the agent dispatcher | It treats this as a stop: it sets the mark, and stops a bound start (proposed) |
| The calling workflow fails or is terminated | The launch goes on, and the result stays with the agent |
| The server restarts | The history is still there. A `headless` agent doesn't notice. Over ACP, the restart [interrupts the turn](../execution.md#a-lost-session-owner), and the launch ends as `failed` with `session-owner-lost` (proposed) |
| A worker restarts | The agent dispatcher goes on waiting. On the worker, the [workload runner](../../workloads/workflows/workload-runner.md) takes the workload over |
| The worker stops reporting after the claim | It keeps waiting. No time limit starts a second agent |
| It fails or goes missing | Every minute, and at its start, the server compares open launches with open agent dispatchers, and starts the missing ones. For a launch with a stop mark, the new dispatcher first looks for a start with the key of the binding. If there is one, it stops it and waits for its end. The launch's end comes after that |
| An update of the server | The update ends the open ones, and the server starts them again. Each step first looks for what an earlier try stored (proposed) |

**An agent dispatcher that starts again reads the launch's row** and goes on from there. With a binding number and no binding, it creates under that key, unless a stop mark is there. With a next profile, it finishes the switch. With a binding and no next profile, it releases or waits.

## Waiting in a calling workflow

`agent.Wait` gets the result from the child that `CreateAgent` started. A failure or an update can replace that child. `Wait` then falls back to an activity, `AwaitLaunch`, which waits on the launch's row and returns the stored result (proposed). It's a wait without a limit on its tries, like the others.

If an update also has to end the calling workflow, this fallback doesn't help. That question is [still open](../../workloads/workflows/workload-dispatcher.md#open-questions).

## Faults

The linked fault pages describe `main`, where one workflow runs the launch on the worker.

| Fault | Effect | What shows it | Response | Score |
| --- | --- | --- | --- | --- |
| [A lost answer to the start](../../../faults/agent-launch-unacknowledged.md) | The caller doesn't know whether the launch exists | The call ends with an error | The same key finds the launch | 2 × 2 = 4 |
| The workflow fails or vanishes | The launch stands still | The every-minute check | Start a new one | 2 × 2 = 4 |
| [An incomplete result](../../../faults/agent-result-incomplete.md) | Part of the output or a draft goes missing | The output says that something is missing | Store it, marked as incomplete | 2 × 2 = 4 |
| A draft fails its schema, without a fault page yet | The caller can't use the draft | The check in `CollectResult` | `failed` with `output-invalid`. There's no second turn to repair it | 2 × 2 = 4 |
| [The account reaches its limit](../../../faults/usage-limit-reached.md) | The launch waits, or the provider refuses its requests | The gateway reports the limit | Hold, or switch the account | 1 × 4 = 4 |
| A stop arrives between binding and release | A stopped agent could run | The mark in the row | `Release` checks the mark. A stopped start never gets a worker | 3 × 1 = 3 |
| A second launch for the same work | Work happens twice | The work key | The server refuses it with `twin` | 2 × 2 = 4 |

## Tests that have to pass

These are proposals, apart from the requirements that they name.

- A restart of the server at each point between the creation and the stored result. There's one workload, one outcome, and no second run of the harness ([records after a restart](../../../../../../../requirements/server/records-after-restart.yaml)).
- A repeated create returns the same launch ([accepted launch](../../../../../../../requirements/server/accepted-launch.yaml), [retried launch](../../../../../../../requirements/server/retried-launch.yaml)).
- A stop at each step before the release. The harness never runs.
- A stop at each step after the release. The result is `cancelled`, and nothing of the workload runs.
- No model request of a workload arrives before its launch is bound.
- A launch without a declared draft fails with `output-missing` ([launch without a result](../../../../../../../requirements/server/launch-without-result.yaml)), and a wrong one with `output-invalid` ([invalid draft](../../../../../../../requirements/server/invalid-draft.yaml)).
- The server refuses a second launch with the same work key.
- An account that reaches its limit at each point before the claim. The launch waits or switches, and keeps its age.
- A silent worker never leads to a second agent.
- Somebody terminates the agent dispatcher, and a new one brings the launch to its end.
- The dispatcher vanishes after it has created the workload and before it binds, and then somebody stops the agent. The launch ends only after the workload has.
