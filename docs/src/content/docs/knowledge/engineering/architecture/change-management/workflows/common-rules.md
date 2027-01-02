---
type: Architecture
title: Common rules of the change management workflows
description: How the workflows of change management wake and get agents their part, with pauses, stops, and time limits.
x-afakt-id: 01mb12wmsrew5stphgzbdvjja3
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T08:07:00Z"
tags: [afakt, change-management, workflows, architecture]
sidebar: {label: Common rules, order: 11}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Common rules of the change management workflows

This page has the rules that the [workflows of change management](index.md) share.

## How they work

The [rules of work management](../../work-management/workflows/common-rules.md#how-they-work) apply here too. The records decide, the only signal is `wake`, and the look at everything open sends it as well. These workflows run on the Temporal worker in the server.

What's new:

- **A wake starts a missing change workflow, but not a missing attempt workflow.** The change workflow gets that wake too. It finds an attempt that's `running` without a workflow, and starts it again with the same ID.
- **The attempt is a child of the change workflow,** and so is a review. If the change workflow fails, both go on.
- **Each workflow changes only its own record.** What another change needs to know, such as a free target, it reads after a wake.

## Agents

A workflow never creates a launch. It uses the [calls for agents](../../work-management/workflows/agents.md#agents-and-their-launches), and writes the agent's ID to its record between `CreateAgent` and `Wait`. A launch has one subject:

| Work | Subject | Agent |
| --- | --- | --- |
| `prepare` | The change (proposed) | First a new one, and then whichever wrote the last version of the steps. If the change has a new target, or that agent no longer exists, a new one takes over |
| `operate` | The attempt (proposed) | A new one for [each step](attempt/steps.md#steps-for-an-agent) that a program can't do. It never wrote any of the steps |
| `Review` | The review | [For each review a new one](../../work-management/workflows/review/reviewers.md#who-may-review), and never one that wrote the steps |

**In the first build, an agent has one launch,** and its answer is the result. That's enough for `prepare` and `Review`. Until `Send` exists, each `prepare` gets a new agent with all the records.

**A new target needs a new agent for `prepare`,** because the grant for `prepare` covers only its original targets. In general, [a task's rights can only shrink](../../agents/identity.md#rights-fixed-at-creation). An authorized caller can [change a conversation's profile](../../agents/tasks-and-conversations.md#changes-of-a-conversations-profile).

**Every launch asks [`MayStart`](../../work-management/workflows/common-rules.md#before-each-launch) first.** For `operate`, one condition doesn't count, and that's the pause (proposed). An attempt has to go on then. Safe mode, restrictions on launches, open launches, and the limit of three failures in a row all count. After `MayStart`, the attempt still needs its permit from [`MayStep`](attempt/steps.md#before-each-step).

**A launch can also go wrong before an agent does anything:**

| What happens | `prepare` | `operate` |
| --- | --- | --- |
| `CreateAgent` returns an error, for example because no worker could run the agent | There's no agent and no launch. It counts as a failed launch, with the reason | The [step has failed](attempt/steps.md#steps-for-an-agent), and hasn't altered anything |
| afakt refuses the launch later | The agent stays, and gets the work again with `Send`. In the first build, that's a new agent | The same as after a launch that failed before its first request |
| The worker stops reporting | The change waits. Until the worker is back or a person ends the launch, [no second agent starts](../../agents/execution.md#agents-in-a-workflow) | The same, but the attempt [can already go back](attempt/steps.md#an-agent-on-an-unreachable-worker) with programs |

## Pauses, stops, and cancellation

| What happens | Change workflow | Attempt workflow |
| --- | --- | --- |
| Somebody [pauses](../../work-management/waiting.md#pauses) the change | It doesn't start anything. Verdicts and answers still arrive, and count after the pause | It goes on to its end, and also goes back if it has to. Its pulls and their reviews go on too |
| A [hold](../environments.md#holds) covers a target | It doesn't start an attempt there, apart from the exceptions for that hold. Steps and reviews go on | It goes on |
| Somebody stops the attempt | The change gets a pause in the name of whoever did that. After the pause, an agent looks at the targets | What's under way ends, and it takes no other step or try. It [doesn't go back](attempt/going-back.md#a-stop) |
| The operator stops everything, or safe mode begins | Its agents stop in the first case. It starts nothing until the operator has ended safe mode | The same as after a stop of the attempt |
| Somebody drops the change | It cancels its review and its agent, waits until both have stopped, and ends | This can't happen here, because the work service refuses it while an attempt of the change is `running` or still [has targets](targets.md#who-has-a-target) |
| Somebody cancels the workflow itself | The next wake starts it again | It treats that as a stop of the attempt |
| The workflow fails | The next wake starts it again. It finds its state in the records | The change workflow starts it again, and it goes on from the [results](attempt/faults.md#after-a-failure-of-the-workflow) |

A pause of a work item covers a change only if it covers each item of that change, as for a pull (proposed).

## Time limits

The [limits of work management](../../work-management/workflows/common-rules.md#time-limits) also apply here, for example to launches. These are new, and first guesses:

| Kind of step | One try | Total for the tries |
| --- | --- | --- |
| A read of a target through its integration | 30 seconds | 10 minutes, or the step's own limit if that's shorter |
| A call that alters a target | 30 seconds | At most three tries within the step's own limit, [each with a permit of its own](attempt/steps.md#before-each-step) |
| An activity that only waits, for example for an outside system | 5 minutes, with a heartbeat every 30 seconds | No limit on its tries. The step that it waits for has one |
| One look of a [check](attempt/steps.md#checks) | 1 minute | It repeats until the check has a result, or until the step's limit |
