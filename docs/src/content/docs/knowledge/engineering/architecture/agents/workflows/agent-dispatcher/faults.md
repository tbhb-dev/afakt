---
type: Architecture
title: Faults of the agent dispatcher
description: The stops, restarts, and upgrades of the agent dispatcher, with its faults and tests.
x-afakt-id: 01mb12wmrkey6s3h2dsp95bx7g
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-29T04:59:00Z"
tags: [afakt, agents, workflows, architecture]
sidebar: {label: Faults, order: 9}
x-afakt-relations:
  describes:
    - ../../../../../../../../requirements/server/records-after-restart.yaml
    - ../../../../../../../../requirements/server/accepted-launch.yaml
    - ../../../../../../../../requirements/server/retried-launch.yaml
    - ../../../../../../../../requirements/server/launch-without-result.yaml
    - ../../../../../../../../requirements/server/invalid-draft.yaml
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Faults of the agent dispatcher

This page says what stops the [agent dispatcher](index.md), what can go wrong in it, and which tests have to pass.

## Stop, cancellation, restarts, and upgrades

| What happens | What the agent dispatcher does |
| --- | --- |
| The task's owner cancels it, or the conversation's owner interrupts its current turn | Each step checks the stop mark in the launch's row. For a bound launch, the server also stops the instance right away, since the dispatcher is waiting for it to end. The dispatcher collects what's there and records the launch as `Cancelled`. Cancellation ends the task. For a conversation, the server records the turn as `Interrupted`, and the conversation can take another message |
| A stop during a wait without an instance, as for an account | The design doesn't say how the wait learns of it. The wait reads the mark with each heartbeat (proposed) |
| Somebody cancels a calling workflow | The caller's code asks the server to cancel the task or interrupt the conversation's current turn. It waits for the result in a context that remains active after cancellation |
| Somebody cancels the agent dispatcher | It treats this as a stop: it sets the mark, and stops a bound instance (proposed) |
| The calling workflow fails or is terminated | The launch goes on, and the result stays with the agent |
| The server restarts | The history is still there. A `Headless` launch doesn't notice. Over the Agent Client Protocol (ACP), the restart [interrupts the turn](../../execution.md#a-lost-session-owner), and the launch ends as `Failed` with `SessionOwnerLost` (proposed) |
| A worker restarts | The agent dispatcher goes on waiting on the instance row. On the worker, [supervisor adoption](../../../workloads/scheduling.md#restart-of-a-worker) restores reporting |
| The worker stops reporting after the claim | It keeps waiting. No time limit starts a second agent |
| It fails or goes missing | Every minute, and at its start, the server compares open launches with open agent dispatchers, and starts the missing ones. For a launch with a stop mark, the new dispatcher first looks for an instance with the key of the binding. If there is one, it stops it and waits for its end. The launch's end comes after that |
| An update of the server | The update ends the open ones, and the server starts them again. Each step first looks for what an earlier try stored (proposed) |

**An agent dispatcher that starts again reads the launch's row** and goes on from there. With a binding number and no binding, it creates under that key, unless a stop mark is there. With a next profile, it finishes the switch. With a binding and no next profile, it releases or waits.

## Waiting in a calling workflow

A caller waits for a task's launch, but only for the message of a conversation.

- **For a task,** `agent.Wait` uses the activity `AwaitLaunch` to wait on the launch's row and return the stored result (proposed).
- **For a conversation,** `Wait` and `Send` use an activity, `AwaitMessage`, which waits on the row of their message and returns [the output stored with it](../../execution.md#agents-in-a-workflow) (proposed). If a launch ends during that message's turn, the activity returns the end with its reason. A message whose turn hasn't started [goes to the next launch](../../execution.md#more-work-for-an-agent), and the wait goes on.

Both activities wait without a limit on their tries, like the others.

If an update ends the calling workflow, its wait ends. The server still keeps the launch and its result. See [updates](../../../workloads/scheduling.md#updates).

## Faults

The linked fault pages describe `main`, where one workflow runs the launch on the worker.

| Fault | Effect | What shows it | Response | Score |
| --- | --- | --- | --- | --- |
| [A lost answer to the start](../../../../faults/agent-launch-unacknowledged.md) | The caller doesn't know whether the launch exists | The call ends with an error | The same key finds the launch | 2 × 2 = 4 |
| The workflow fails or vanishes | The launch stands still | The every-minute check | Start a new one | 2 × 2 = 4 |
| [An incomplete result](../../../../faults/agent-result-incomplete.md) | Part of the output goes missing | The output says that something is missing | Store it, marked as incomplete | 2 × 2 = 4 |
| The [output is missing or invalid](../../../../faults/output-invalid.md), as for a `results.json` that doesn't fit its schema | The caller can't use the output | The check of `results.json` | `Failed` with a reason such as `OutputInvalid`. There's no second turn to repair it | 2 × 2 = 4 |
| [The account reaches its limit](../../../../faults/usage-limit-reached.md) | The launch waits, or the provider refuses its requests | The gateway reports the limit | Hold, or switch the account | 1 × 4 = 4 |
| A stop arrives between binding and release | A stopped agent could run | The mark in the row | `Release` checks the mark. A stopped instance never gets a worker | 3 × 1 = 3 |
| A second launch for the same work | Work happens twice | The work key | The server refuses it with `Twin` | 2 × 2 = 4 |

## Tests that have to pass

These are proposals, apart from the requirements that they name.

- A restart of the server at each point between the creation and the stored result. There's one workload, one outcome, and no second run of the harness ([records after a restart](../../../../../../../../requirements/server/records-after-restart.yaml)).
- A repeated create returns the same launch ([accepted launch](../../../../../../../../requirements/server/accepted-launch.yaml), [retried launch](../../../../../../../../requirements/server/retried-launch.yaml)).
- A stop at each step before the release. The harness never runs.
- A stop at each step after the release. The result is `Cancelled`, and nothing of the workload runs.
- No model request of a workload arrives before its launch is bound.
- A launch without a required output fails with `OutputMissing` ([launch without a result](../../../../../../../../requirements/server/launch-without-result.yaml)), and one with a wrong `results.json` with `OutputInvalid` ([invalid draft](../../../../../../../../requirements/server/invalid-draft.yaml)).
- The server refuses a second launch with the same work key.
- An account that reaches its limit at each point before the claim. The launch waits or switches, and keeps its age.
- A silent worker never leads to a second agent.
- Somebody terminates the agent dispatcher, and a new one brings the launch to its end.
- The dispatcher vanishes after it has created the workload and before it binds, and then the owner cancels the task or interrupts the conversation's current turn. The launch ends only after the instance has.
