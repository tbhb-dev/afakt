---
type: Architecture
title: Faults of the attempt workflow
description: What a pause, a cancellation, or a failure does to an attempt, and the faults of the attempt workflow with their scores.
x-afakt-id: 01mb12wmmceacajrf162gkj9wx
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T08:07:00Z"
tags: [afakt, change-management, workflows, architecture]
sidebar: {label: Faults, order: 9}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Faults of the attempt workflow

This page says what stops the [attempt workflow](index.md) and what can go wrong in it.

## Pause, cancel, and failure

This workflow goes on during a pause, and [a stop](going-back.md#a-stop) ends it. Nobody cancels it by hand. If it happens anyway, that counts as a stop.

### After a failure of the workflow

The change workflow starts it again, with the same ID. The new run reads the results, and goes on from there. The first row that fits is the one that counts:

| The records say | It goes on with |
| --- | --- |
| The attempt has the mark of a stop | [The tables for stops](going-back.md#a-stop), whatever else the records say |
| Nothing is left to do, because the last step is `done` or the last way back has worked | `EndAttempt` |
| No step has begun | The first step |
| A step has begun, but has no result | `LookAtStep`. If its agent is still at work, the workflow waits for the end of that launch first, for as long as [the step's time lasts](steps.md#an-agent-on-an-unreachable-worker). If the step has happened, its check follows, and otherwise the step fails |
| The attempt has turned around | The way back of the newest step that isn't `undone` |
| The newest step that has begun is `done`, and another one follows | That next step, with a new [permit](steps.md#before-each-step) |

For that, the attempt's record keeps the time and the cause of the turn (proposed). A new run would otherwise go forward again.

## Faults

The [common faults](../../../work-management/workflows/faults.md#common-faults) can happen here too. The scores mean the same as there, and are guesses. [A person's wrong observation](../change/faults.md#faults) can also end an attempt as `halfway`. It's in the table of the change workflow.

| Fault | Effect | What shows it | Response | Score |
| --- | --- | --- | --- | --- |
| A way back fails | The target is neither as before nor as wanted | The check after it | End as `halfway`, keep the targets, and have an agent look | 3 × 2 = 6, critical |
| A step has happened, but its answer never arrived | The step could run twice, or the attempt could miss that it has to undo it | A step without a result | `LookAtStep` before another try, and before going back | 3 × 2 = 6, critical |
| A check passes, although the product doesn't work | The change is `done`, and users have the damage | The checks of the environment, or an incident | Restore the service with a new change. A routine procedure [loses its permission](../../permission.md#when-it-stops-being-routine) | 3 × 3 = 9, critical |
| Somebody alters the target by hand during the attempt | A check or a way back meets something that it doesn't expect | `RunCheck`, or the integration's comparison | Go back as far as it fits, or else end as `halfway` | 3 × 2 = 6, critical |
| An outside system doesn't finish its step after a stop | The target changes, although everything should stand still | The integration still sees movement there after the step's time | Show the target in the answer to the operator, who can stop that system. End as `halfway` | 3 × 2 = 6, critical |
| The grant doesn't end with the attempt | An agent could still alter a target | The time limit of the grant, and a comparison of open grants with running attempts | End the grant. `EndAttempt` never leaves a launch open | 4 × 1 = 4, critical |
| A request with a credential does more than its step says | An agent alters something that nobody has approved | The server compares each request with the grant before it adds the credential. The record of the requests shows what got through | Refuse it, and go back. If one got through, correct the integration's list, and take the permission away from each procedure with that operation | 4 × 2 = 8, critical |
| A new secret gets into a result, a log, or the history of the workflow | Whoever reads that has the secret | A test for each operation whose answer contains one, and a search for the stored value in what `RunStep` returns | Return nothing. Tell the operator, and replace the secret with a new change | 4 × 2 = 8, critical |
| The worker of an agent stops reporting | The step has no result, and the attempt can't end | The launch shows as unreachable | [End the grant, and go back without an agent](steps.md#an-agent-on-an-unreachable-worker) | 2 × 2 = 4 |
| An outside system takes a way back for a repetition of its step | It answers with the old result, and the target isn't as before | The check of the way back | End as `halfway`. The direction in the [key](steps.md#one-key-for-each-action) prevents this | 3 × 1 = 3 |
| Safe mode begins because of a damaged database | The attempt can't store its end | The failed `EndAttempt` | Take no further step, and try until the database works | 2 × 2 = 4 |
| Another attempt has the freed target, and doesn't end | The way back waits, and the targets stay between two states | The wait is past its limit | Tell the operator, who can stop the other one | 2 × 2 = 4 |
