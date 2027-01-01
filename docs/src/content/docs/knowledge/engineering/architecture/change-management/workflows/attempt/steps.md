---
type: Architecture
title: Steps in the attempt workflow
description: The conditions and the check for each step of an attempt, and who does it.
x-afakt-id: 01mb12wmkzfb2t7skcdy783t6q
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T08:07:00Z"
tags: [afakt, change-management, workflows, architecture]
sidebar: {label: Steps, order: 1}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Steps in the attempt workflow

This page says how the [attempt workflow](index.md) gets one step done and checked.

## Before each step

`MayStep` gives the [permit](../../../fdir/responses.md#restrictions) for one try of a step. It runs right before each of these:

- a step, and a way back,
- each further try of an action that `RunStep` or `OpenPull` has tried before,
- each `Send` that gives an agent its step again.

That way, a stop between two tries also counts. These are its conditions:

1. Nobody has stopped the attempt.
2. afakt isn't in safe mode.
3. The target has no other restriction.

If one of the first two isn't true, that's a stop. For the third, the workflow waits and looks again every minute, because a fault may be over soon. After an hour, afakt tells somebody. The step's own time begins with its first permit, and a further try doesn't get more.

**A pause and a hold aren't on this list.** They keep attempts from starting, and never leave one in the middle.

**If the step is for an agent, `MayStart` comes first,** [without the condition about pauses](../common-rules.md#agents). Safe mode, restrictions on launches, and other open launches hold the agent back as they do elsewhere. After the third failed launch in a row, there's no question in the middle of an attempt. The step has failed, and the attempt goes back.

The first step that's [up to the operator](../change/permission.md#how-long-a-permission-counts) uses up their yes. `MayStep` stores that together with the permit. Further tries of that step belong to the same yes.

## Who does a step

| Step for | What the workflow does | The step is over when |
| --- | --- | --- |
| A program in the server | Runs `RunStep` | The activity returns |
| An outside system, such as Argo CD | Asks it with `RunStep`, and then waits for its answer or for a wake from the integration | The system says that it's finished |
| An agent | [Creates one for `operate`](#steps-for-an-agent) | Its launch has ended |
| A person | [Files a request](#steps-for-a-person) of the kind `Action` | The request has closed as `Fulfilled`. If afakt [can't read the target](../targets.md#targets-that-afakt-cant-read), the reply also says what's there now |
| A pull, such as a new version number in a configuration file | Opens the pull with a commit from a program. The [pull workflow](../../../work-management/workflows/pull/index.md) does the rest, and [doesn't wait for the target](../targets.md#pulls-with-configuration-files), because this attempt has it | The pull has merged |

Each step has a time limit in its version. An answer, a request's ending, or a merge after that doesn't count as success. The attempt has turned around by then, and its way back begins by [looking at what happened](going-back.md#going-back).

**A pull of a step never gets a `Fix`** (proposed). If its reviewer asks for changes, a check fails again after [one repeat](../../../work-management/workflows/pull/index.md#pulls-of-an-attempt), it has a conflict, or its merge fails, the step has failed. This workflow learns of it through a wake, and closes the pull. The next version of the steps can then bring a better one.

### One key for each action

The key of an action consists of the attempt, the number of the step, and the direction (proposed). The direction is `forward` or `back`. Whatever is outside the workflow gets this key:

- the outside system's own key against repetition, if it takes one,
- the [work key](../../../../../terms/work-key.md) of an agent's launch,
- the search for a question, a request, or a pull that an earlier try has made.

Each try has the same key, also after the workflow had to start again. A step and its way back never share one. Otherwise, the outside system could take the way back for a repetition, and answer with the old result without doing anything.

### Steps for a person

The request has the step and its time limit. The workflow waits for [its ending](../../../request-management/requests.md#states-and-endings) (proposed):

- **After `Fulfilled`,** the step is over, and its check follows.
- **After `Duplicate`,** the workflow follows the linked request, whose ending counts in the same way. The step's time doesn't start again. If that request ended before the step began, the workflow opens it again, so that somebody acts for this attempt too.
- **After `Declined`, `Withdrawn`, or `Expired`,** the step has failed, with the reason, and the attempt goes back. For a way back, the attempt is then `halfway`.
- **If the step's time is over first,** the step has failed too, and afakt withdraws the request, so that nobody acts on it later.

### Steps for an agent

- **Each step gets a new agent** (proposed), with rights for this step alone. The launch has to end after its step, because the check and the next permit come before anything else happens.
- **It gets** the step, the reason for the change, and the results so far. It doesn't get a credential.
- **The server passes its requests on,** if the grant allows them for the step that's under way. The record of these requests is the evidence, and not what the agent says.
- **The workflow keeps the step's deadline itself.** Once the step's time is over, it ends the grant for this step, and then the launch. That includes a launch that still waits for a worker. The launch's `timeLimit` isn't enough, because it begins with the claim and stays the same for each `Send`.
- **If afakt refuses to create the agent,** `CreateAgent` returns the reason, and there's no launch to wait for. The step has failed without altering anything. A way back has failed too, so the attempt is `halfway`.
- **If the launch fails before the server has passed on a request,** nothing has happened. That includes a launch that afakt refuses. The same agent then gets the step again with `Send`, after a new `MayStart` and a new permit, while the step's time lasts. In the first build, without `Send`, the step has failed.
- **If it fails after that,** the result is `unknown` until the check has looked at the target.
- **An agent that ends with a question hasn't done its step.** The attempt goes back, and the question goes to the next `prepare`.

### An agent on an unreachable worker

If the worker stops reporting, nobody knows whether the agent still works. Its launch ends only once the worker is back or a person ends it, and [no other agent starts](../../../agents/execution.md#agents-in-a-workflow) before that. But the target shouldn't have to wait as long. At the end of the step's time, this happens (proposed):

1. **The server ends the grant for this step.** From then on, it doesn't pass on any request of that agent, so the agent can't alter the target any more. If it has passed one on already, it waits for the answer.
2. **The attempt turns around.** Ways back for a program or a person run at once. One for an agent waits until the open launch has ended.
3. **The attempt doesn't end before that launch has ended,** also if every way back has worked. Otherwise, the next `prepare` would start beside it.
4. **After an hour, afakt tells somebody,** who can end the launch.

A step for an agent that still answers doesn't need this, because the workflow itself can end the launch as soon as the step's time is over.

## Checks

A check says “passed”, “failed”, or “not yet”. After “not yet”, the workflow looks again with each wake. Without a wake, it looks after 10 seconds, and then less and less often, until there are 5 minutes between two looks. When the step's time is over, “not yet” becomes “failed”.

A check that can't reach its target says “not yet” too. It never says “passed” without an answer from there. If the target has no integration, that answer is [what a person has seen](../targets.md#targets-that-afakt-cant-read).

- **Each result goes into the attempt's record at once,** and has a time and evidence. That's so for every step and every way back, also for the last one. `EndAttempt` refuses an end without them.
- **If a step alters two targets, both have to pass.**
- **The check runs against the target,** and never against the agent's report. Its evidence has a time after the end of the step.
- **Some checks take days,** for example when a day has to pass without any use of an old key. Meanwhile, the attempt has only the targets of this step and the later ones.
