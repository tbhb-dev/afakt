---
type: Index
title: Workflows of change management
description: How Temporal workflows take a change from the first request to the proof that it worked. Covers who starts which workflow, who has a target, configuration files, targets that afakt can't read, how agents get their part, pauses and stops, and what the model still lacks.
status: draft
updated: "2026-12-29"
tags: [afakt, change-management, workflows, architecture]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Workflows of change management

The [change model](../index.md) says which records there are. These pages say what moves them. For that, afakt has two workflows in Temporal. None of it has code yet, and everything on these pages is a proposal.

| Workflow | One run takes care of | It ends when |
| --- | --- | --- |
| [Change](change.md) | One change, from its reason to its end | The change is `done` or `dropped` |
| [Attempt](attempt.md) | One attempt to carry out one version of the steps | The attempt is `succeeded`, `undone`, or `halfway` |

**An attempt has a workflow of its own,** because its steps never change. The change can get new steps or a pause in the meantime, and the attempt goes on as it began.

**The permission doesn't have one.** The workflows for [reviews](../../work-management/workflows/review.md) and [questions](../../work-management/workflows/question.md) get the verdict and the operator's answer. Whether these still count is a [condition](change.md#conditions-for-the-start) that afakt checks right before each attempt.

## Rules from the model

The workflows keep these rules of the model, and the pages only say how. [Gaps in the model](#gaps-in-the-model) lists everything that they add.

| Rule | Where |
| --- | --- |
| `prepare` works on a change, and `operate` on an attempt | [Work for agents](../index.md#work-for-agents) |
| Another agent reviews the steps, and if a fact is unknown, the stricter row counts | [Who decides](../permission.md#who-decides) |
| A target has one attempt at a time, and the oldest change goes first | [Changes to the same target](../environments.md#changes-to-the-same-target) |
| A merge of configuration files waits for its turn at the target, except for a pull of the attempt there | [Configuration files](../environments.md#configuration-files) |
| An attempt that's `halfway` keeps its targets, and nobody can drop its change until a check shows that nothing breaks | [Failed attempts](../changes.md#failed-attempts) |
| Each step needs a permit. After a stop, a program finishes its step, and an agent's step is `unknown` | [Failed attempts](../changes.md#failed-attempts) and [holds](../environments.md#holds) |
| Without an integration, only a person can alter a target | [Targets](../environments.md#targets) |

## Who starts what

![A person, an agent, the server, an integration, or the work item workflow writes a change. The work service then starts the change workflow. That one starts a review for each version that needs a verdict, and an attempt once the permission is there and it gets the targets. If one of the two workflows asks something, the work service starts the question workflow. It also starts the pull workflow if a step opens a pull. Dashed lines mark everything that these pages don't describe.](./starts.d2)

Each kind of start has one starter, as in [work management](../../work-management/workflows/index.md#who-starts-what):

| Start | Only starter | When |
| --- | --- | --- |
| Change workflow | The work service | Somebody has written a change, and it's `open` |
| Review of a version of the steps | The change workflow | The version needs a verdict |
| Attempt workflow | The change workflow | The attempt's record is there, but not its workflow |
| Work of the kind `prepare` | The change workflow | The change needs steps, or a look at its targets after an attempt |
| Work of the kind `operate` | The attempt workflow | The next step is for an agent |
| Question workflow | The work service, as for every question | The change needs a yes or some advice, or a step is for a person |
| Pull workflow | The work service, as for every pull | There's a new pull, such as one that a step opened |

**Builds don't start here.** If an agent has to write code, that's a work item. Its [build](../../work-management/workflows/build.md) opens the pull, and that pull is a blocker of the change.

**An attempt opens only the pulls of its own steps.** In those, a program has written the commit, such as a new version number in a file.

### Who writes a change

| Writer | When |
| --- | --- |
| A person | They want something to be different |
| An agent, whatever its kind of work (proposed) | It needs another agent to do something that isn't code |
| The [work item workflow](../../work-management/workflows/work-item.md#changes-of-a-plan) | An approved plan contains the change, and the earlier parts of that plan are over |
| The server | It compares its records with what should be there. An environment lacks [its newest release](../environments.md#environments), for example, or a credential expires soon |
| An [integration](../../project-management/integrations.md) | A pull with [configuration files](#pulls-with-configuration-files) has merged, and doesn't belong to an attempt |

- **They only write the record.** The work service sees an open change, and starts its workflow. If the work item of an agent can't go on before the change is over, the change becomes a blocker of the item (proposed).
- **The same cause never leads to a second change.** Whoever writes one looks for an open one with that cause first, in the same transaction.
- **Writing one doesn't permit anything.** The steps [need their own permission](change.md#who-has-to-decide). That matters because an agent may have the idea from a text that it has read, and that text could come from a stranger. The [faults of a change](change.md#faults) have this case.
- **A change from outside starts nothing,** because it's [already `done`](../changes.md#changes-from-outside) when afakt writes it.

## How they work

The [rules of work management](../../work-management/workflows/index.md#how-they-work) apply here too. The records decide, the only signal is `wake`, and the look at everything open sends it as well. These workflows run on the Temporal worker in the server.

What's new:

- **A wake starts a missing change workflow, but not a missing attempt workflow.** The change workflow gets that wake too. It finds an attempt that's `running` without a workflow, and starts it again with the same ID.
- **The attempt is a child of the change workflow,** and so is a review. If the change workflow fails, both go on.
- **Each workflow changes only its own record.** What another change needs to know, such as a free target, it reads after a wake.

## Targets

### Who has a target

At most one attempt that's `running` has a target. Any number that ended `halfway` can have it too, since they do nothing there. Each of these moves is one transaction, so a target is never free by accident:

| What happens | What becomes of the targets |
| --- | --- |
| An attempt starts | It gets each of them, or none |
| It's the next attempt of a change that's `halfway` | It also takes over everything that the `halfway` attempt still has, together with its place in the line (proposed) |
| A step's check has passed, and no later step alters its target | That target is free |
| The attempt goes back | It takes back the targets that were free already |
| It ends as `succeeded` or `undone` | Each of them is free |
| It ends as `halfway` | It keeps the ones that it has |
| The targets of a `halfway` attempt [remain unchanged](attempt.md#after-a-halfway-attempt), and `DropChange` ends the change | They're free |
| A [separate pull with configuration files](#pulls-with-configuration-files) meets [every other condition](../../work-management/workflows/pull.md#targets-of-configuration-files) for its merge | It gets each of them, or none |
| afakt takes back its check on that pull, or the pull closes | They're free |
| That pull merges | The target passes from the pull to its change, and then to the attempt |

**While a `halfway` attempt has a target, only these can work there,** one after the other:

1. An attempt for an incident. The `halfway` one keeps its place, and is there again afterward. Its next steps start from what the targets look like then.
2. Another attempt that goes back. It waits only for one that's `running`.
3. The next attempt of the same change. If two changes are `halfway` there, one for an incident goes first, and otherwise the older one. The other waits until that change is over.

A `halfway` attempt stays `halfway` in the history, also after another one has taken its targets over. For that reason, `DropChange` checks whether an attempt still has targets, and not how it ended.

### Pulls with configuration files

Some of these pulls are the work of an attempt, because one of its steps or ways back opened them. Every other one is a **separate pull**. The [model](../environments.md#configuration-files) treats the two differently, and so do the workflows:

| | Separate pull | Pull of an attempt |
| --- | --- | --- |
| Who opens it | The build of a work item, or a person | The attempt workflow |
| Does the merge wait for the target? | Yes, for its turn. The pull takes the target as the last condition, right before afakt's check passes | No, because its attempt has the target already |
| Does it wait for a [hold](../environments.md#holds)? | Yes, unless it's for an incident | No |
| Does it wait for a pause? | Yes, like every pull | No, and neither does its review. Otherwise, a pause could leave the attempt in the middle (proposed) |
| What follows `changes-requested`, a failed check, a conflict, or a failed merge? | The pull workflow starts a `fix` | The pull workflow [returns the failure](../../work-management/workflows/pull.md#pulls-of-an-attempt), and the step has failed. A `fix` would alter what somebody has approved (proposed). A failed check gets one repeat first, because the reason can be outside the pull |
| What follows the merge? | A change with one step, which has the target from the beginning | The check of the step. There's no second change |

**A separate pull can lose its target again.** If afakt takes its check back, or the pull closes, the target is free. A change for an incident goes first here too. The pull then leaves the merge queue before it gives the target up. A change that has the target from a merge gives it up as well, as long as its attempt hasn't started.

**The change after a merge doesn't wait for a hold that began later** (proposed), because the program applies the files anyway. A pause and safe mode still count.

**After a merge, these workflows rely on the integration.** It records the merge, and its own workflows are a separate design. This is what it has to do:

1. **Tell the two kinds apart.** Before `OpenPull` calls the forge, it writes the repository and the source branch into the attempt's record, with the step (proposed). Even the first event about the pull then finds it there.
2. **For a separate pull, write the change.** That happens in the transaction that records the merge. The change has the commit as its cause, one step that applies this commit, and the verdict and the yes from the pull. It also gets the target there.
3. **For the pull of an attempt, record only the merge.** The attempt workflow gets a wake, and nobody writes a change.
4. **Find the change again after a second read.** The same commit never leads to two.
5. **Write the change after a merge by hand too.** If another attempt has the target at that moment, the change gets in line like any other. The pull workflow [records what was missing](../../work-management/workflows/pull.md#merges-by-the-forge).

### Targets that afakt can't read

Without an [integration](../environments.md#targets), afakt neither reaches nor reads a target. A person does both, and agents don't get steps there. Whatever the person sees becomes an **observation** (proposed), which has the target, the facts, the time, and the name of that person.

| When | With an integration | Without one |
| --- | --- | --- |
| An agent writes the steps | It reads the target | It asks a person for the facts that it needs, and the version names them as the source |
| Right before the start | `ReadTargets` compares the target with the version | A person gets a question once nothing else is missing. `ReadTargets` compares their observation |
| A step, or its way back | A program, an agent, or a person does it | Only a person. `CheckSteps` refuses any other step |
| The check | `RunCheck` looks at the target | With their “done”, the person writes what they see now. `RunCheck` compares that with what the step says. If the check comes later, that's another question |
| A look after a failure | `LookAtStep` reads the target | It asks a person |

- **A person says what's there, and not whether it worked.** The version has the values that the check expects, and a program compares them. That's less certain than a reading, so the result says who saw it.
- **An observation before the start counts for one attempt,** and for an hour (a guess). It also stops counting if afakt has altered the target since. Then the workflow asks again.
- **Without an answer, nothing counts as seen.** The change waits before the start. During an attempt, the check says “not yet” until the step's time is over.
- **These changes are always up to the operator,** because no integration has a list that says what an operation there does. That's the [stricter row](change.md#who-has-to-decide).
- **An integration that's down is something else.** Then the change waits, and nobody looks in its place.

## Agents

A workflow never creates a launch. It uses the [calls for agents](../../work-management/workflows/index.md#agents-and-their-launches), and writes the agent's ID to its record between `CreateAgent` and `Wait`. A launch has one subject:

| Work | Subject | Agent |
| --- | --- | --- |
| `prepare` | The change (proposed) | First a new one, and then whichever wrote the last version of the steps. If the change has a new target, or that agent no longer exists, a new one takes over |
| `operate` | The attempt (proposed) | A new one for [each step](attempt.md#steps-for-an-agent) that a program can't do. It never wrote any of the steps |
| `review` | The review | [For each review a new one](../../work-management/workflows/review.md#who-may-review), and never one that wrote the steps |

**In the first build, an agent has one launch,** and its answer is the result. That's enough for `prepare` and `review`. Until `Send` exists, each `prepare` gets a new agent with all the records.

**A new target needs a new agent for `prepare`,** because it means the right to read one more place. The rights of an agent [never grow](../permission.md#access-for-one-attempt).

**Every launch asks [`MayStart`](../../work-management/workflows/index.md#before-each-launch) first.** For `operate`, one condition doesn't count, and that's the pause (proposed). An attempt has to go on then. Safe mode, restrictions on launches, open launches, and the limit of three failures in a row all count. After `MayStart`, the attempt still needs its permit from [`MayStep`](attempt.md#before-each-step).

**A launch can also go wrong before an agent does anything:**

| What happens | `prepare` | `operate` |
| --- | --- | --- |
| `CreateAgent` returns an error, for example because no worker could run the agent | There's no agent and no launch. It counts as a failed launch, with the reason | The [step has failed](attempt.md#steps-for-an-agent), and hasn't altered anything |
| afakt refuses the launch later | The agent stays, and gets the work again with `Send`. In the first build, that's a new agent | The same as after a launch that failed before its first request |
| The worker stops reporting | The change waits. Until the worker is back or a person ends the launch, [no second agent starts](../../agents/execution.md#agents-in-a-workflow) | The same, but the attempt [can already go back](attempt.md#an-agent-on-an-unreachable-worker) with programs |

## Pauses, stops, and cancellation

| What happens | Change workflow | Attempt workflow |
| --- | --- | --- |
| Somebody [pauses](../../work-management/waiting.md#pauses) the change | It doesn't start anything. Verdicts and answers still arrive, and count after the pause | It goes on to its end, and also goes back if it has to. Its pulls and their reviews go on too |
| A [hold](../environments.md#holds) covers a target | It doesn't start an attempt there, apart from the exceptions for that hold. Steps and reviews go on | It goes on |
| Somebody stops the attempt | The change gets a pause in the name of whoever did that. After the pause, an agent looks at the targets | What's under way ends, and it takes no other step or try. It [doesn't go back](attempt.md#a-stop) |
| The operator stops everything, or safe mode begins | Its agents stop in the first case. It starts nothing until the operator has ended safe mode | The same as after a stop of the attempt |
| Somebody drops the change | It cancels its review and its agent, waits until both have stopped, and ends | This can't happen here, because the work service refuses it while an attempt of the change is `running` or still [has targets](#who-has-a-target) |
| Somebody cancels the workflow itself | The next wake starts it again | It treats that as a stop of the attempt |
| The workflow fails | The next wake starts it again. It finds its state in the records | The change workflow starts it again, and it goes on from the [results](attempt.md#after-a-failure-of-the-workflow) |

A pause of a work item covers a change only if it covers each item of that change, as for a pull (proposed).

## Time limits

The [limits of work management](../../work-management/workflows/index.md#time-limits) also apply here, for example to launches. These are new, and first guesses:

| Kind of step | One try | Total for the tries |
| --- | --- | --- |
| A read of a target through its integration | 30 seconds | 10 minutes, or the step's own limit if that's shorter |
| A call that alters a target | 30 seconds | At most three tries within the step's own limit, [each with a permit of its own](attempt.md#before-each-step) |
| An activity that only waits, for example for an outside system | 5 minutes, with a heartbeat every 30 seconds | No limit on its tries. The step that it waits for has one |
| One look of a [check](attempt.md#checks) | 1 minute | It repeats until the check has a result, or until the step's limit |

## Gaps in the model

The workflows need more than the [change model](../index.md) has today. Each row here is an addition to it and a proposal, with its reason on the page.

| Gap | Proposal |
| --- | --- |
| How does afakt know [whether a step is up to the operator](change.md#who-has-to-decide)? | The integration's list of operations says it for each one. For anything that isn't in the list, the operator decides |
| May an agent start a [routine change by itself](change.md#who-has-to-decide)? | Only one whose kind of work has the right to request changes. For any other, a reviewer judges first whether the change should happen |
| How long does [a yes count](change.md#how-long-a-permission-counts)? | Until a step that's up to the operator has begun once |
| Where does afakt see [which way the steps lead](attempt.md#after-a-halfway-attempt)? | Each version says `forward`, `back`, or `stay` |
| What does an attempt that [begins `halfway`](attempt.md#after-a-halfway-attempt) end as if it goes back? | As `halfway`, because that's where it began |
| How does a new run know that an attempt [is going back](attempt.md#after-a-failure-of-the-workflow)? | The attempt's record has the time and the cause of the turn |
| Which function does the [permit for a step](attempt.md#before-each-step) belong to? | A new one, `alter-target`. It needs `store-records` and `use-secret` |
| Where does the next launch find the agent that wrote the steps? | The change has a field for it, as an item has for its plan |
| How does a `halfway` attempt [pass its targets on](#who-has-a-target)? | `StartAttempt` does it for the next attempt of the same change, in one transaction |
| Who decides about a version that says [`stay`](change.md#who-has-to-decide)? | Always a reviewer, also if every target is disposable. That row comes before the one for disposable targets |
| Where are the results of its checks? | With the version, because there's no attempt |
| How does afakt know what a target [without an integration](#targets-that-afakt-cant-read) looks like? | From an observation by a person |
| Which [pulls belong to an attempt](#pulls-with-configuration-files)? | The attempt's record has the repository, the source branch, the step, and the direction |
| Which files belong to which target? | The target's integration knows which folder of which repository it applies |
| What makes two tries of a step [the same action](attempt.md#one-key-for-each-action)? | The attempt, the number of the step, and its direction |

### Gaps in work management

| Gap | Proposal |
| --- | --- |
| Which agents [may write a change](#who-writes-a-change)? | Every kind of work, as with work items. The [table of rights](../../work-management/agents.md#rights-of-each-kind) has only two kinds for it. This one gives agents more rights, so it's also an [open question](#open-questions) |
| Can a work item wait for a change? | Yes. A change can be a blocker of an item, and has a row among the [kinds of wait](../../work-management/waiting.md#kinds-of-wait) |
| Who writes the changes that an approved [plan](../../work-management/work-items.md#plan) contains? | The work item workflow, [with `OpenChanges`](../../work-management/workflows/work-item.md#changes-of-a-plan). It then waits for them as for its pulls |
| Who has the target between the merge of [configuration files](../environments.md#configuration-files) and the change for it? | The pull, if it's [a separate one](#pulls-with-configuration-files). A free target without a hold is then one more [condition for its merge](../../work-management/workflows/pull.md#conditions-for-the-merge), and the pull takes the target with it. After the merge, the change has it. For a pull of an attempt, that condition doesn't exist |
| How does the pull workflow treat a [pull of an attempt](#pulls-with-configuration-files)? | A `fix` [never starts for it](../../work-management/workflows/pull.md#pulls-of-an-attempt), and its failure goes back to the attempt. Neither the merge nor the review waits for a pause |
| Can [`MayStart`](#agents) leave out the pause? | Yes, for `operate`, and for the review of a pull that belongs to an attempt |
| What does the integration do [after a merge](#pulls-with-configuration-files) of configuration files? | It writes the change and passes the target on, or only records the merge if the pull belongs to an attempt |
| What does the [reviewer of a change](../../work-management/workflows/review.md#inputs-for-the-reviewer) get? | The steps, what the targets looked like and who saw it, what else uses them, the results of earlier attempts, the procedure, and who wrote the change |

## The earlier workflow

An earlier design of this factory had one workflow for a change. Its parts are here, or have another place:

| Earlier part | Now |
| --- | --- |
| It held a pull back until the change could merge | The [pull workflow](../../work-management/workflows/pull.md#conditions-for-the-merge) does that. A free target is one more condition |
| It followed the merged change until the computer itself showed the result | The [check after each step](attempt.md#checks) |
| Each change had a class, and that decided who approves it | The [facts about its steps](change.md#who-has-to-decide). Nobody picks a class |
| The approval was for one exact plan | It's for [one version of the steps](change.md#how-long-a-permission-counts) |
| A change waited while a question was open, or while the whole factory ran in a restricted mode | The state `asking`, and [safe mode or a pause](#pauses-stops-and-cancellation) |
| Issues on GitHub had the state | Dropped, because the records in afakt's database have it |

## Not on these pages

- **How a release gets onto each computer of an environment,** and in which order the environments of customers follow. For an attempt, a deployment is a step like any other. [RFC 0007](../../../../rfcs/0007-deployments/index.md) proposes that the program that deploys has the order of the computers, and the channels have the order of the environments. Deployments then don't get an area of their own.
- **Operations for [containment](../permission.md#containment).** The server does them at once, without a change. Their review belongs to the workflow for incidents.

## Open questions

1. **Does an attempt go back by itself after a stop?** The proposal is no. Whoever says stop wants nothing else to happen, and going back alters the targets too. The price is that somebody has to look at them afterward.
2. **Does a pause let a running attempt finish?** The proposal is yes, because `halfway` is worse than either end. A stop is there for everything else.
3. **May every agent write a change?** The proposal is yes, because it's only a request. If the agent's kind of work has no right to request changes, [a reviewer looks first](change.md#who-has-to-decide). The price is that the idea can come from a stranger's text, and a reviewer or the operator has to notice that. As the other choice, these agents write a work item, and a person or a responder makes the change out of it.
4. **Should the first build wait until agents can send requests with a credential?** The proposal is no, because the first steps can be for programs and people alone. Work of the kind `operate` follows later, with a security review of its own. Before that, afakt needs [a gateway that adds the credentials](../permission.md#missing-parts), and limits for single requests.
