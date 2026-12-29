---
type: Architecture
title: Attempt workflow
description: How afakt carries out one version of a change's steps, and goes back after a failure. Covers the states and moves of the workflow, programs, agents, and people, checks, stops, activities, limits, faults, and records.
x-afakt-id: 01mb0a1yj6e3j8x78bvvwjr04n
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T07:10:00Z"
tags: [afakt, change-management, workflows, architecture]
sidebar: {label: Attempt, order: 2}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Attempt workflow

One run of this workflow is one [attempt](../changes.md#attempts) to do what one version of a change's steps says. After each step comes its check. If something fails, the attempt goes back. Everything here is a proposal.

| | |
| --- | --- |
| Started by | The [change workflow](change.md), as a child, after `StartAttempt` has written the attempt |
| ID | `attempt/ATTEMPT`, with the ID of the attempt's record |
| Ends | With the attempt `succeeded`, `undone`, or `halfway` |
| Starts | Agents for `operate`, one after the other |

It doesn't decide whether the change is right or allowed. That's over before it starts, and [the change workflow](change.md#conditions-for-the-start) has taken the targets for it.

## States

![An attempt starts in acting, once it has its targets. When a step is over, checking follows. If the check passes, the next step leads back to acting. After the last check, the attempt has succeeded, or is undone if its steps led back. A step or a check that fails leads to going-back. From there, the attempt ends as undone if everything is as before, and as halfway if a way back is missing or fails.](./attempt.d2)

| State | What happens |
| --- | --- |
| `acting` | A program, an agent, or a person does one step |
| `checking` | A program looks whether the step has worked |
| `going-back` | The ways back run, the newest step first |

The diagram leaves out an attempt that [began `halfway`](#after-a-halfway-attempt), and the [stops](#a-stop), which can end any attempt in each of these states.

The record says `running` during all three. The other states are the same in the [model](../changes.md#attempts).

## Moves

| From | When | To | What the workflow does |
| --- | --- | --- | --- |
| Start | The attempt is `running`, and has its targets | `acting` | Opens the [grant](../permission.md#access-for-one-attempt), and begins the first step |
| `acting` | The step is over | `checking` | Runs its check |
| `acting` | The step failed, its time is over, or the server refused a request of its agent | `going-back` | Stores the cause and the time of the turn |
| `checking` | The check passes, and another step follows | `acting` | Runs `StoreResult`, which also frees each target whose last step this was. Then it begins the next step |
| `checking` | The last check passes, and the steps led forward | `succeeded` | Runs `EndAttempt` |
| `checking` | The last check passes, and the steps [led back](#after-a-halfway-attempt) | `undone` | Runs `EndAttempt` |
| `checking` | The check fails, or hasn't passed within its time | `going-back` | Stores the cause and the time of the turn |
| `going-back` | Every way back has worked, and the targets are as they were before the change | `undone` | Runs `EndAttempt` |
| `going-back` | A way back is missing, fails, or no longer fits, or the attempt [began `halfway`](#after-a-halfway-attempt) and is there again | `halfway` | Runs `EndAttempt`, which keeps the targets |
| `acting` | A [stop](#a-stop) arrives before the first step has begun | `undone`, or `halfway` if the attempt began that way | Runs `EndAttempt` |
| `acting`, `checking`, `going-back` | A stop arrives later | `halfway` | Ends what's under way, as [the table for stops](#a-stop) says. Then it runs `EndAttempt` |

## Before each step

`MayStep` gives the [permit](../../fdir/responses.md#restrictions) for one step. It also runs before each way back. These are its conditions:

1. Nobody has stopped the attempt.
2. afakt isn't in safe mode.
3. The target has no other restriction.

If one of the first two isn't true, that's a stop. For the third, the workflow waits and looks again every minute, because a fault may be over soon. After an hour, afakt tells somebody. The step's own time only begins with its permit.

**A pause and a hold aren't on this list.** They keep attempts from starting, and never leave one in the middle.

The first step that's [up to the operator](change.md#how-long-a-permission-counts) uses up their yes. `MayStep` stores that together with the permit.

## Who does a step

| Step for | What the workflow does | The step is over when |
| --- | --- | --- |
| A program in the server | Runs `RunStep` | The activity returns |
| An outside system, such as Argo CD | Asks it with `RunStep`, and then waits for its answer or for a wake from the integration | The system says that it's finished |
| An agent | [Creates one for `operate`](#steps-for-an-agent) | Its launch has ended |
| A person | Asks a [question](../../work-management/workflows/question.md) with the request | The answer is “done” |
| A pull, such as a new version number in a configuration file | Opens the pull with a commit from a program. The [pull workflow](../../work-management/workflows/pull.md) does the rest | The pull has merged |

Each step has a time limit in its version. An answer or a merge after that doesn't count as success. The attempt has turned around by then, and its way back begins by [looking at what happened](#going-back).

### Steps for an agent

- **Each step gets a new agent** (proposed), with rights for this step alone. The launch has to end after its step, because the check and the next permit come before anything else happens.
- **It gets** the step, the reason for the change, and the results so far. It doesn't get a credential.
- **The server passes its requests on,** if the grant allows them for the step that's under way. The record of these requests is the evidence, and not what the agent says.
- **If the launch fails before the server has passed on a request,** nothing has happened. The same agent then gets the step again, with `Send`, while the step's time lasts. In the first build, without `Send`, the step has failed.
- **If it fails after that,** the result is `unknown` until the check has looked at the target.
- **An agent that ends with a question hasn't done its step.** The attempt goes back, and the question goes to the next `prepare`.

## Checks

A check says “passed”, “failed”, or “not yet”. After “not yet”, the workflow looks again with each wake. Without a wake, it looks after 10 seconds, and then less and less often, until there are 5 minutes between two looks. When the step's time is over, “not yet” becomes “failed”.

A check that can't reach its target says “not yet” too. It never says “passed” without an answer from there.

- **If a step alters two targets, both have to pass.**
- **The check runs against the target,** and never against the agent's report. Its evidence has a time after the end of the step.
- **Some checks take days,** for example when a day has to pass without any use of an old key. Meanwhile, the attempt has only the targets of this step and the later ones.

## Going back

Nobody has to approve this, because the reviewer has seen each [way back](../changes.md#steps).

1. **Look at the step that failed.** `LookAtStep` says whether it has altered something. If not, there's nothing to undo there.
2. **Run its way back, and check the target.** A way back is a step as well, for a program, an agent, or a person. It has its own permit and its own time limit.
3. **Go on with the step before it,** until the first one.
4. **Take a freed target again.** If another attempt runs there, this one [is next](../environments.md#changes-to-the-same-target). Then it reads the target, because the way back may no longer fit.
5. **Stop at the first one that doesn't work.** If a step without a way back has already happened, or a way back fails, the attempt is `halfway`. It leaves the earlier steps alone, because their ways back expect that the later ones have worked. Take a key that somebody has deleted. If the attempt then removed the new one as well, the product would have none.

**The workflow closes a pull that hasn't merged yet.** If it has merged, the outside system stops applying the files and returns to the earlier state. A second pull then corrects them, and the attempt isn't over before that one [has merged](../environments.md#configuration-files).

## After a halfway attempt

The attempt has ended, but keeps its targets. The change workflow has an agent look at them and write new steps, which need [their own permission](change.md#who-has-to-decide). The next attempt of this change takes the targets over.

Each version says which way it leads (proposed):

| Way | Meaning | If its last check passes |
| --- | --- | --- |
| `forward` | To what the change is for. That's the usual case | The attempt has `succeeded`, and the change is `done` |
| `back` | From a `halfway` attempt to the state before the change | The attempt is `undone`, and the change is still `open` |
| `stay` | The targets remain as is. It has checks but no actions. This version always needs a verdict, because a reviewer has to judge whether the checks show that nothing breaks | There's no attempt. The change workflow runs the checks and [drops the change](change.md#moves) |

If an attempt began `halfway` and fails, its ways back lead only to where it began. That isn't the state before the change, so it's `halfway` again, and not `undone`.

## A stop

The operator can stop one attempt, or everything. During an incident, an agent that [contains damage](../permission.md#containment) can also stop an attempt, but only at the targets of that incident. A stop is a mark on the attempt that never goes away. A wake follows, and if it doesn't arrive, the next `MayStep` finds the mark.

| Under way at that moment | What happens |
| --- | --- |
| Nothing yet | The attempt is `undone`, because nothing is different. If it began `halfway`, it's `halfway` again |
| A step by a program | It finishes this step, and the check looks once. If that was the last step and the check passes, the attempt is over as usual. Otherwise, it's `halfway` |
| A step by an outside system | The integration cancels it there, if the system has a way to do that. Without an answer, the result is `unknown` |
| A step by an agent | The agent's grant ends first, and then its launch. The result is `unknown` |
| A step by a person | The question ends as `withdrawn`, and the result is `unknown` |
| A wait for a pull | The workflow closes the pull, because a later merge would alter the target without an attempt. If the forge is down, it tries until that works. After a stop of everything, [the pull workflow](../../work-management/workflows/pull.md#pauses-and-stops) prevents the merge as well |
| A check | It looks once more, as after a step by a program |
| A way back | The same as for a step. The attempt doesn't go further back |

**A stop never leads to `going-back`.** Going back would alter the targets again, and whoever stops something doesn't want that. After it, there's [a pause on the change](index.md#pauses-stops-and-cancellation), or afakt is in safe mode. Once that's over, an agent looks at the targets.

## Activities

| Activity | What it does | If it runs twice |
| --- | --- | --- |
| `ReadAttempt` | Reads the attempt with its version, results, and targets, and the mark of a stop | It only reads |
| `MayStep` | Gives the [permit](#before-each-step) for one step, and stores the start of the step | It gives a new permit for the same step |
| `OpenGrant` | Allows the operations of this version at its targets | It finds the grant of this attempt |
| `RunStep` | Does the action of one step or one way back. If the answer has a new secret, it stores that, and returns only the name | It first looks whether the action has happened. If the outside system takes a key against repetition, that's the attempt with the number of the step |
| `CreateAgent`, `Wait`, `Send`, `RecordAgent` | The [calls for an agent](index.md#agents), and the link between the launch and the attempt | They find what the first try has made |
| `Ask` | The same as [for a work item](../../work-management/workflows/work-item.md#activities) | |
| `OpenPull`, `ClosePull` | Opens the pull of a step, or closes it if it hasn't merged | It finds the pull of that step, or sees that somebody has closed it |
| `RunCheck` | Looks once whether the targets are as the step says | It only reads |
| `LookAtStep` | Says whether a step has altered its target, from afakt's own records and from the target | It only reads |
| `StoreResult` | Stores the result of a step with its time and evidence, and frees the targets that nothing later alters | It finds the result of that step |
| `RetakeTarget` | Takes a freed target again, or keeps the place in the line | It has the target or the place already |
| `EndAttempt` | Ends the grant and stores the state of the attempt. Unless that's `halfway`, it frees the targets in the same transaction | The attempt has ended already |

**`RunStep` has at most three tries** (a guess). Apart from a clear refusal, a failure doesn't say whether the action has happened. It looks before each try, and after the last one, the result is `unknown`.

## Signals and waits

`wake` comes after an answer, a merge, a stop, or a change that the integration has seen at a target.

| It waits for | Ends with | Limit |
| --- | --- | --- |
| A step by an outside system, an agent, or a person | The answer, or the launch's result | The step's own time limit, and then the attempt goes back |
| The merge of a pull | A wake after it | The same |
| A check | A look with a clear answer | The same |
| The end of a restriction | Another look, every minute | 1 hour, and then afakt tells somebody |
| A freed target, on the way back | A wake when it's free | 1 hour, and then afakt tells somebody |

There's no limit for the whole attempt, because each part has one. During a long check, it sometimes starts over with an empty history, but never while an agent works.

## Pause, cancel, and failure

This workflow goes on during a pause, and [a stop](#a-stop) ends it. Nobody cancels it by hand. If it happens anyway, that counts as a stop.

### After a failure of the workflow

The change workflow starts it again, with the same ID. The new run reads the results, and goes on from there:

| The records say | It goes on with |
| --- | --- |
| No step has begun | The first step |
| A step has begun, but has no result | `LookAtStep`. If its agent is still at work, the workflow waits for the end of that launch first. If the step has happened, its check follows, and otherwise the step fails |
| The attempt has turned around | The way back of the newest step that isn't `undone` |
| The last check has passed | `EndAttempt` |

For that, the attempt's record keeps the time and the cause of the turn (proposed). A new run would otherwise go forward again.

## Records

It writes the result of each step with its evidence, the time and the cause of the turn, the state of the attempt, and which targets are free. The links to its launches, questions, and pulls come from here too. It never changes the steps or the state of the change.

**It doesn't open an incident.** The [checks of the environment](../environments.md#deployments) do that, if they still fail after the attempt has gone back. The incident then gets a link to the change.

## Faults

The [common faults](../../work-management/workflows/index.md#common-faults) can happen here too. The scores mean the same as there, and are guesses.

| Fault | Effect | What shows it | Response | Score |
| --- | --- | --- | --- | --- |
| A way back fails | The target is neither as before nor as wanted | The check after it | End as `halfway`, keep the targets, and have an agent look | 3 × 2 = 6, critical |
| A step has happened, but its answer never arrived | The step could run twice, or the attempt could miss that it has to undo it | A step without a result | `LookAtStep` before another try, and before going back | 3 × 2 = 6, critical |
| A check passes, although the product doesn't work | The change is `done`, and users have the damage | The checks of the environment, or an incident | Restore the service with a new change. A routine procedure [loses its permission](../permission.md#when-it-stops-being-routine) | 3 × 3 = 9, critical |
| Somebody alters the target by hand during the attempt | A check or a way back meets something that it doesn't expect | `RunCheck`, or the integration's comparison | Go back as far as it fits, or else end as `halfway` | 3 × 2 = 6, critical |
| An outside system goes on after a stop | The target changes, although everything should stand still | The integration still sees movement there | Show the target in the answer to the operator, and try until it has stopped | 3 × 2 = 6, critical |
| The grant doesn't end with the attempt | An agent could still alter a target | The time limit of the grant, and a comparison of open grants with running attempts | End the grant. Its launch is over by then | 4 × 1 = 4, critical |
| Safe mode begins because of a damaged database | The attempt can't store its end | The failed `EndAttempt` | Take no further step, and try until the database works | 2 × 2 = 4 |
| Another attempt has the freed target, and doesn't end | The way back waits, and the targets stay between two states | The wait is past its limit | Tell the operator, who can stop the other one | 2 × 2 = 4 |

## Open questions

1. **Should one agent do all steps of an attempt?** The proposal is a new one for each step. Its rights then end with the step, but it doesn't know what the one before it has seen beyond the results.
2. **Does the attempt go back at once if a check fails that may recover?** The proposal is to wait until the end of the step's time only for “not yet”. A clear failure turns the attempt around at once.
