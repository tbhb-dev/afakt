---
type: Architecture
title: Attempt workflow
description: How afakt carries out one version of a change's steps, and goes back after a failure. Covers the states and moves of the workflow, programs, agents, and people, checks, stops, activities, limits, faults, and records.
x-afakt-id: 01mb0a1yj6e3j8x78bvvwjr04n
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T08:07:00Z"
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

It doesn't decide whether the change is right or allowed. That's over before it starts, and [`StartAttempt`](change.md#conditions-for-the-start) has given it the targets. If an earlier attempt of the change was `halfway`, they came from that one.

## States

![An attempt starts in acting, once it has its targets. When a step is over, checking follows. If the check passes, the next step leads back to acting. After the last check, the attempt has succeeded, or is undone if its steps led back. A step or a check that fails leads to going-back. From there, the attempt ends as undone if everything is as before, and as halfway if a way back is missing or fails.](./attempt.d2)

| State | What happens |
| --- | --- |
| `acting` | A program, an agent, or a person does one step |
| `checking` | A program looks whether the step has worked |
| `going-back` | The ways back run, the newest step first |

The diagram leaves out an attempt that [began `halfway`](#after-a-halfway-attempt), and the [stops](#a-stop), which can end any attempt in each of these states. Another try and the next way back aren't there either, because the state remains the same.

The record says `running` during all three. The other states are the same in the [model](../changes.md#attempts).

## Moves

| From | When | To | What the workflow does |
| --- | --- | --- | --- |
| Start | The attempt is `running`, and has its targets | `acting` | Opens the [grant](../permission.md#access-for-one-attempt), and begins the first step |
| `acting` | The step is over | `checking` | Runs its check |
| `acting` | A try failed, and the step has time and tries left | `acting` | Asks for [a new permit](#before-each-step), and tries again. The new try looks first whether the action has happened |
| `acting` | The step failed, its time is over, or the server refused a request of its agent | `going-back` | Runs `StoreResult` with `failed` or `unknown`, and with the cause and the time of the turn |
| `checking` | The check passes, and another step follows | `acting` | Runs `StoreResult` with `done` and the evidence, which also frees each target whose last step this was. Then it begins the next step |
| `checking` | The last check passes, and the steps led forward | `succeeded` | Runs `StoreResult` with `done` and the evidence, and then `EndAttempt` |
| `checking` | The last check passes, and the steps [led back](#after-a-halfway-attempt) | `undone` | The same |
| `checking` | The check fails, or hasn't passed within its time | `going-back` | Runs `StoreResult` with `failed` and the evidence, and with the cause and the time of the turn |
| `going-back` | A way back has worked, and there's an earlier step | `going-back` | Runs `StoreResult` with `undone` and the evidence, and goes on with that step |
| `going-back` | Every way back has worked, and the targets are as they were before the change | `undone` | Runs `StoreResult` for the last one, and then `EndAttempt` |
| `going-back` | A way back is missing, fails, or no longer fits, or the attempt [began `halfway`](#after-a-halfway-attempt) and is there again | `halfway` | Runs `StoreResult` if a way back has run, and then `EndAttempt`, which keeps the targets |
| `acting` | A [stop](#a-stop) arrives before the first step has begun | `undone`, or `halfway` if the attempt began that way | Runs `EndAttempt` |
| `acting`, `checking`, `going-back` | A stop arrives later | `succeeded` or `undone` if there was nothing more to do, and otherwise `halfway` | Ends what's under way, as [the tables for stops](#a-stop) say. Then it runs `StoreResult` and `EndAttempt` |

## Before each step

`MayStep` gives the [permit](../../fdir/responses.md#restrictions) for one try of a step. It runs right before each of these:

- a step, and a way back,
- each further try of an action that `RunStep` or `OpenPull` has tried before,
- each `Send` that gives an agent its step again.

That way, a stop between two tries also counts. These are its conditions:

1. Nobody has stopped the attempt.
2. afakt isn't in safe mode.
3. The target has no other restriction.

If one of the first two isn't true, that's a stop. For the third, the workflow waits and looks again every minute, because a fault may be over soon. After an hour, afakt tells somebody. The step's own time begins with its first permit, and a further try doesn't get more.

**A pause and a hold aren't on this list.** They keep attempts from starting, and never leave one in the middle.

**If the step is for an agent, `MayStart` comes first,** [without the condition about pauses](index.md#agents). Safe mode, restrictions on launches, and other open launches hold the agent back as they do elsewhere. After the third failed launch in a row, there's no question in the middle of an attempt. The step has failed, and the attempt goes back.

The first step that's [up to the operator](change.md#how-long-a-permission-counts) uses up their yes. `MayStep` stores that together with the permit. Further tries of that step belong to the same yes.

## Who does a step

| Step for | What the workflow does | The step is over when |
| --- | --- | --- |
| A program in the server | Runs `RunStep` | The activity returns |
| An outside system, such as Argo CD | Asks it with `RunStep`, and then waits for its answer or for a wake from the integration | The system says that it's finished |
| An agent | [Creates one for `operate`](#steps-for-an-agent) | Its launch has ended |
| A person | Asks a [question](../../work-management/workflows/question.md) with the request | The answer is “done”. If afakt [can't read the target](index.md#targets-that-afakt-cant-read), it also says what's there now |
| A pull, such as a new version number in a configuration file | Opens the pull with a commit from a program. The [pull workflow](../../work-management/workflows/pull.md) does the rest, and [doesn't wait for the target](index.md#pulls-with-configuration-files), because this attempt has it | The pull has merged |

Each step has a time limit in its version. An answer or a merge after that doesn't count as success. The attempt has turned around by then, and its way back begins by [looking at what happened](#going-back).

**A pull of a step never gets a `fix`** (proposed). If its reviewer asks for changes, a check fails again after [one repeat](../../work-management/workflows/pull.md#pulls-of-an-attempt), it has a conflict, or its merge fails, the step has failed. This workflow learns of it through a wake, and closes the pull. The next version of the steps can then bring a better one.

### One key for each action

The key of an action consists of the attempt, the number of the step, and the direction (proposed). The direction is `forward` or `back`. Whatever is outside the workflow gets this key:

- the outside system's own key against repetition, if it takes one,
- the [work key](../../../../terms/work-key.md) of an agent's launch,
- the search for a question or a pull that an earlier try has made.

Each try has the same key, also after the workflow had to start again. A step and its way back never share one. Otherwise, the outside system could take the way back for a repetition, and answer with the old result without doing anything.

### Steps for an agent

- **Each step gets a new agent** (proposed), with rights for this step alone. The launch has to end after its step, because the check and the next permit come before anything else happens.
- **It gets** the step, the reason for the change, and the results so far. It doesn't get a credential.
- **The server passes its requests on,** if the grant allows them for the step that's under way. The record of these requests is the evidence, and not what the agent says.
- **Its launch has a time limit,** which is what's left of the step's time.
- **If afakt refuses to create the agent,** `CreateAgent` returns the reason, and there's no launch to wait for. The step has failed without altering anything. A way back has failed too, so the attempt is `halfway`.
- **If the launch fails before the server has passed on a request,** nothing has happened. That includes a launch that afakt refuses. The same agent then gets the step again with `Send`, after a new `MayStart` and a new permit, while the step's time lasts. In the first build, without `Send`, the step has failed.
- **If it fails after that,** the result is `unknown` until the check has looked at the target.
- **An agent that ends with a question hasn't done its step.** The attempt goes back, and the question goes to the next `prepare`.

### An agent on an unreachable worker

If the worker stops reporting, nobody knows whether the agent still works. Its launch ends only once the worker is back or a person ends it, and [no other agent starts](../../agents/execution.md#agents-in-a-workflow) before that. But the target shouldn't have to wait as long. At the end of the step's time, this happens (proposed):

1. **The server ends the grant for this step.** From then on, it doesn't pass on any request of that agent, so the agent can't alter the target any more. If it has passed one on already, it waits for the answer.
2. **The attempt turns around.** Ways back for a program or a person run at once. One for an agent waits until the open launch has ended.
3. **The attempt doesn't end before that launch has ended,** also if every way back has worked. Otherwise, the next `prepare` would start beside it.
4. **After an hour, afakt tells somebody,** who can end the launch.

A step for an agent that still answers doesn't need this, because its launch ends with the step's time.

## Checks

A check says “passed”, “failed”, or “not yet”. After “not yet”, the workflow looks again with each wake. Without a wake, it looks after 10 seconds, and then less and less often, until there are 5 minutes between two looks. When the step's time is over, “not yet” becomes “failed”.

A check that can't reach its target says “not yet” too. It never says “passed” without an answer from there. If the target has no integration, that answer is [what a person has seen](index.md#targets-that-afakt-cant-read).

- **Each result goes into the attempt's record at once,** and has a time and evidence. That's so for every step and every way back, also for the last one. `EndAttempt` refuses an end without them.
- **If a step alters two targets, both have to pass.**
- **The check runs against the target,** and never against the agent's report. Its evidence has a time after the end of the step.
- **Some checks take days,** for example when a day has to pass without any use of an old key. Meanwhile, the attempt has only the targets of this step and the later ones.

## Going back

Nobody has to approve this, because the reviewer has seen each [way back](../changes.md#steps).

1. **Look at the step that failed.** `LookAtStep` says whether it has altered something. If not, there's nothing to undo there.
2. **Run its way back, and check the target.** A way back is a step as well, for a program, an agent, or a person. It has its own permit and its own time limit.
3. **Go on with the step before it,** until the first one.
4. **Take a freed target again.** If another attempt runs there, this one [is next](../environments.md#changes-to-the-same-target). It doesn't wait for one that's `halfway`. Then it reads the target, because the way back may no longer fit.
5. **Stop at the first one that doesn't work.** If a step without a way back has already happened, or a way back fails, the attempt is `halfway`. It leaves the earlier steps alone, because their ways back expect that the later ones have worked. Take a key that somebody has deleted. If the attempt then removed the new one as well, the product would have none.

**The workflow closes a pull that hasn't merged yet.** If it has merged, the outside system stops applying the files and returns to the earlier state. A second pull then corrects them, and the attempt isn't over before that one [has merged](../environments.md#configuration-files). After that, the system applies the files again.

**That second pull belongs to the attempt too.** As with every [pull of an attempt](index.md#pulls-with-configuration-files), its merge doesn't wait for the target, a hold, or a pause, and doesn't lead to another change. It still needs a verdict. If the pull workflow [returns a failure](../../work-management/workflows/pull.md#pulls-of-an-attempt), such as a reviewer who asks for changes, this way back has failed. The workflow closes the pull, and the attempt is `halfway`.

## After a halfway attempt

The attempt has ended, but keeps its targets. The change workflow has an agent look at them and write new steps, which need [their own permission](change.md#who-has-to-decide). When the next attempt of this change starts, it takes the targets over in the same transaction. [Who has a target](index.md#who-has-a-target) says who else may work there until then.

Each version says which way it leads (proposed):

| Way | Meaning | If its last check passes |
| --- | --- | --- |
| `forward` | To what the change is for. That's the usual case | The attempt has `succeeded`, and the change is `done` |
| `back` | From a `halfway` attempt to the state before the change, at each target that the change has altered | The attempt is `undone`, and the change is still `open`. It has no targets any more, so somebody can also drop it |
| `stay` | The targets remain as is. It has checks but no actions, for each target that the change has altered. This version always needs a verdict, also for a [disposable environment](change.md#who-has-to-decide), because a reviewer has to judge whether the checks show that nothing breaks | There's no attempt. The change workflow runs the checks. Then [`DropChange`](change.md#the-end-of-a-halfway-change) ends the change and frees the targets of the `halfway` attempt |

If an attempt began `halfway` and fails, its ways back lead only to where it began. That isn't the state before the change, so it's `halfway` again, and not `undone`.

## A stop

The operator can stop one attempt, or everything. During an incident, an agent that [contains damage](../permission.md#containment) can also stop an attempt, but only at the targets of that incident. A stop is a mark on the attempt that never goes away. A wake follows, and if it doesn't arrive, the next `MayStep` finds the mark.

First, what's under way comes to its end:

| Under way at that moment | What happens |
| --- | --- |
| A step by a program | It finishes this step, and the check looks once. If the try has failed, there's no other |
| A step by an outside system | That's a program too, so it finishes. The workflow waits for the answer until the step's time is over, and then the check looks once. Without an answer, the result is `unknown` |
| A step by an agent | The agent's grant ends first, and then its launch. The result is `unknown`. If its worker doesn't report, the attempt [ends after the launch](#an-agent-on-an-unreachable-worker) |
| A step by a person | The question ends as `withdrawn`, and the result is `unknown` |
| A wait for a pull | The workflow closes the pull, because a later merge would alter the target without an attempt. If the forge is down, it tries until that works. After a stop of everything, [the pull workflow](../../work-management/workflows/pull.md#pauses-and-stops) prevents the merge as well. If the pull has merged already, that's a step by an outside system |
| A check | It looks once more |
| A way back | The same as for a step |
| Nothing, because the attempt is between two steps or waits for something | Nothing |

Then the attempt ends at once. What's left to do decides its state, and the first row that fits is the one that counts:

| At that point | State |
| --- | --- |
| No step has ever begun | `undone`, because nothing is different. If the attempt began `halfway`, it's `halfway` again |
| The last step is over, and its check has passed | As without a stop: `succeeded`, or `undone` if the steps led back |
| The last way back is over, its check has passed, and the attempt didn't begin `halfway` | `undone`, also as without a stop |
| Anything else, such as another step, a result that's `unknown`, or a check that says “not yet” | `halfway` |

**A stop never leads to `going-back`.** Going back would alter the targets again, and whoever stops something doesn't want that. After it, there's [a pause on the change](index.md#pauses-stops-and-cancellation), or afakt is in safe mode. Once that's over, an agent looks at the targets.

## Activities

| Activity | What it does | If it runs twice |
| --- | --- | --- |
| `ReadAttempt` | Reads the attempt with its version, results, targets, and the failures of its pulls, and the mark of a stop | It only reads |
| `MayStart` | Says whether [a launch can begin](index.md#agents), without the condition about pauses | It only reads |
| `MayStep` | Gives the [permit](#before-each-step) for one try, and stores the start of the step | It gives a new permit for the same step |
| `OpenGrant` | Allows the operations of this version at its targets | It finds the grant of this attempt |
| `RunStep` | Tries the action of one step or one way back once. If the answer has a new secret, it stores that, and returns only the name | It first looks whether the action has happened. The outside system gets the [key of the action](#one-key-for-each-action), if it takes one |
| `CreateAgent`, `Wait`, `Send`, `RecordAgent` | The [calls for an agent](index.md#agents), and the link between the launch and the attempt | They find what the first try has made |
| `Ask` | The same as [for a work item](../../work-management/workflows/work-item.md#activities) | |
| `OpenPull`, `ClosePull` | Opens the pull of a step or a way back, or closes it if it hasn't merged. Before the call to the forge, `OpenPull` writes the [link between the pull and the attempt](index.md#pulls-with-configuration-files) | It finds the pull with the same key, or sees that somebody has closed it |
| `RunCheck` | Looks once whether the targets are as the step says. For a target without an integration, it compares the observation | It only reads |
| `LookAtStep` | Says whether a step has altered its target, from afakt's own records and from the target or an observation | It only reads |
| `StoreResult` | Stores the result of each step and each way back with its time and evidence, also of the last one. If another step follows, it frees the targets that nothing later alters. At a turn, it also stores the time and the cause | It finds the result of that step in that direction |
| `RetakeTarget` | Takes a freed target again, or keeps the place in the line | It has the target or the place already |
| `EndAttempt` | Checks that each step that has begun has a result, and that no launch of the attempt is open. Then it ends the grant and stores the state of the attempt. Unless that's `halfway`, it frees the targets in the same transaction | The attempt has ended already |

**An action has at most three tries** (a guess). Temporal doesn't repeat `RunStep` or `OpenPull` by itself, because a stop can arrive between two tries. The workflow repeats them, each time with a new permit from `MayStep`. Unless it's a clear refusal, a failure doesn't say whether the action has happened. The next try looks first. After the last one, the result is `unknown`. `ClosePull` has no such limit, because it has to work after a stop too.

## Signals and waits

`wake` comes after an answer, a merge, a stop, or a change that the integration has seen at a target.

| It waits for | Ends with | Limit |
| --- | --- | --- |
| A step by an outside system or a person | The answer | The step's own time limit, and then the attempt goes back |
| A step by an agent | The launch's result | The launch's time limit, which is the rest of the step's time. If its worker doesn't report, [the open launch comes first](#an-agent-on-an-unreachable-worker) |
| The merge of a pull | A wake after it, or after the pull workflow has [returned a failure](../../work-management/workflows/pull.md#pulls-of-an-attempt) | The step's own time limit, and then the attempt goes back |
| A check | A look with a clear answer, or a person's observation | The same |
| The end of a restriction | Another look, every minute | 1 hour, and then afakt tells somebody |
| A freed target, on the way back | A wake when it's free | 1 hour, and then afakt tells somebody |

There's no limit for the whole attempt, because each part has one. During a long check, it sometimes starts over with an empty history, but never while an agent works.

## Pause, cancel, and failure

This workflow goes on during a pause, and [a stop](#a-stop) ends it. Nobody cancels it by hand. If it happens anyway, that counts as a stop.

### After a failure of the workflow

The change workflow starts it again, with the same ID. The new run reads the results, and goes on from there. The first row that fits is the one that counts:

| The records say | It goes on with |
| --- | --- |
| The attempt has the mark of a stop | [The tables for stops](#a-stop), whatever else the records say |
| Nothing is left to do, because the last step is `done` or the last way back has worked | `EndAttempt` |
| No step has begun | The first step |
| A step has begun, but has no result | `LookAtStep`. If its agent is still at work, the workflow waits for the end of that launch first, for as long as [the step's time lasts](#an-agent-on-an-unreachable-worker). If the step has happened, its check follows, and otherwise the step fails |
| The attempt has turned around | The way back of the newest step that isn't `undone` |

For that, the attempt's record keeps the time and the cause of the turn (proposed). A new run would otherwise go forward again.

## Records

For each step and each way back, also for the last one, this workflow writes the result with its evidence. A person's observations during the attempt are part of that evidence. The time and the cause of the turn come from here too, and so do the state of the attempt and the list of targets that are free. Its launches, questions, and pulls get a link, which has the step and the direction. It never changes the steps or the state of the change.

**It doesn't open an incident.** The [checks of the environment](../environments.md#deployments) do that, if they still fail after the attempt has gone back. The incident then gets a link to the change.

## Faults

The [common faults](../../work-management/workflows/index.md#common-faults) can happen here too. The scores mean the same as there, and are guesses.

| Fault | Effect | What shows it | Response | Score |
| --- | --- | --- | --- | --- |
| A way back fails | The target is neither as before nor as wanted | The check after it | End as `halfway`, keep the targets, and have an agent look | 3 × 2 = 6, critical |
| A step has happened, but its answer never arrived | The step could run twice, or the attempt could miss that it has to undo it | A step without a result | `LookAtStep` before another try, and before going back | 3 × 2 = 6, critical |
| A check passes, although the product doesn't work | The change is `done`, and users have the damage | The checks of the environment, or an incident | Restore the service with a new change. A routine procedure [loses its permission](../permission.md#when-it-stops-being-routine) | 3 × 3 = 9, critical |
| Somebody alters the target by hand during the attempt | A check or a way back meets something that it doesn't expect | `RunCheck`, or the integration's comparison | Go back as far as it fits, or else end as `halfway` | 3 × 2 = 6, critical |
| An outside system doesn't finish its step after a stop | The target changes, although everything should stand still | The integration still sees movement there after the step's time | Show the target in the answer to the operator, who can stop that system. End as `halfway` | 3 × 2 = 6, critical |
| The grant doesn't end with the attempt | An agent could still alter a target | The time limit of the grant, and a comparison of open grants with running attempts | End the grant. `EndAttempt` never leaves a launch open | 4 × 1 = 4, critical |
| A request with a credential does more than its step says | An agent alters something that nobody has approved | The server compares each request with the grant before it adds the credential. The record of the requests shows what got through | Refuse it, and go back. If one got through, correct the integration's list, and take the permission away from each procedure with that operation | 4 × 2 = 8, critical |
| A new secret gets into a result, a log, or the history of the workflow | Whoever reads that has the secret | A test for each operation whose answer contains one, and a search for the stored value in what `RunStep` returns | Return nothing. Tell the operator, and replace the secret with a new change | 4 × 2 = 8, critical |
| The worker of an agent stops reporting | The step has no result, and the attempt can't end | The launch shows as unreachable | [End the grant, and go back without an agent](#an-agent-on-an-unreachable-worker) | 2 × 2 = 4 |
| An outside system takes a way back for a repetition of its step | It answers with the old result, and the target isn't as before | The check of the way back | End as `halfway`. The direction in the [key](#one-key-for-each-action) prevents this | 3 × 1 = 3 |
| Safe mode begins because of a damaged database | The attempt can't store its end | The failed `EndAttempt` | Take no further step, and try until the database works | 2 × 2 = 4 |
| Another attempt has the freed target, and doesn't end | The way back waits, and the targets stay between two states | The wait is past its limit | Tell the operator, who can stop the other one | 2 × 2 = 4 |

## Open questions

1. **Should one agent do all steps of an attempt?** The proposal is a new one for each step. Its rights then end with the step, but it doesn't know what the one before it has seen beyond the results.
2. **Does the attempt go back at once if a check fails that may recover?** The proposal is to wait until the end of the step's time only for “not yet”. A clear failure turns the attempt around at once.
3. **May an attempt go back while the launch of its agent is still open?** The proposal is yes, but only with programs and people, and after the grant has ended. To wait is simpler, but a target could then be half changed until a computer is back.
4. **Which requests of an agent get a credential?** The proposal is only operations from the integration's list, at the targets of the step, and over HTTPS. For whatever isn't on the list, the server doesn't add one, even if the step mentions it. The [parts for this](../permission.md#missing-parts) are still missing. Until they exist, [every step is for a program or a person](index.md#open-questions).
