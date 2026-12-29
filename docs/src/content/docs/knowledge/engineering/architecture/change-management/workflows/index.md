---
type: Index
title: Workflows of change management
description: How Temporal workflows take a change from the first request to the proof that it worked. Covers who starts which workflow, how agents get their part, pauses and stops, and what the model still lacks.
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

## Who starts what

![A person, an agent, the server, or an integration writes a change. The work service then starts the change workflow. That one starts a review for each version that needs a verdict, and an attempt once the permission is there and the targets are free. If one of the two workflows asks something, the work service starts the question workflow. It also starts the pull workflow if a step opens a pull. Dashed lines mark everything that these pages don't describe.](./starts.d2)

Each kind of start has one starter, as in [work management](../../work-management/workflows/index.md#who-starts-what):

| Start | Only starter | When |
| --- | --- | --- |
| Change workflow | The work service | Somebody has written a change, and it's `open` |
| Review of a version of the steps | The change workflow | The version needs a verdict |
| Attempt workflow | The change workflow | The attempt's record is there, but not its workflow |
| Work of the kind `prepare` | The change workflow | The change needs steps, or a look at its targets after an attempt |
| Work of the kind `operate` | The attempt workflow | The next step is for an agent |
| Question workflow | The work service, as for every question | The change needs a yes or some advice, or a step is for a person |
| Pull workflow | The work service, as for every pull | A step opens a pull |

**Builds don't start here.** If a step is a pull, a program writes the commit, such as a new version number in a file. If an agent has to write code, that's a work item, and its pull is a blocker of the change.

### Who writes a change

| Writer | When |
| --- | --- |
| A person | They want something to be different |
| An agent | It needs another agent to do something that isn't code |
| The server | It compares its records with what should be there. An environment lacks [its newest release](../environments.md#environments), for example, or a credential expires soon |
| An [integration](../../project-management/integrations.md) | A pull with [configuration files](../environments.md#configuration-files) has merged |

- **They only write the record.** The work service sees an open change, and starts its workflow. If the work item of an agent can't go on before the change is over, the change becomes a blocker of the item (proposed).
- **The same cause never leads to a second change.** Whoever writes one looks for an open one with that cause first, in the same transaction.
- **Writing one doesn't permit anything.** The steps [need their own permission](change.md#who-has-to-decide).
- **A change from outside starts nothing,** because it's [already `done`](../changes.md#changes-from-outside) when afakt writes it.

## How they work

The [rules of work management](../../work-management/workflows/index.md#how-they-work) apply here too. The records decide, the only signal is `wake`, and the look at everything open sends it as well. These workflows run on the Temporal worker in the server.

What's new:

- **A wake starts a missing change workflow, but not a missing attempt workflow.** The change workflow gets that wake too. It finds an attempt that's `running` without a workflow, and starts it again with the same ID.
- **The attempt is a child of the change workflow,** and so is a review. If the change workflow fails, both go on.
- **Each workflow changes only its own record.** What another change needs to know, such as a free target, it reads after a wake.

## Agents

A workflow never creates a launch. It uses the [calls for agents](../../work-management/workflows/index.md#agents-and-their-launches), and writes the agent's ID to its record between `CreateAgent` and `Wait`. A launch has one subject:

| Work | Subject | Agent |
| --- | --- | --- |
| `prepare` | The change (proposed) | First a new one, and then whichever wrote the last version of the steps |
| `operate` | The attempt (proposed) | A new one for [each step](attempt.md#steps-for-an-agent) that a program can't do. It never wrote any of the steps |
| `review` | The review | [For each review a new one](../../work-management/workflows/review.md#who-may-review), and never one that wrote the steps |

**In the first build, an agent has one launch,** and its answer is the result. That's enough for `prepare` and `review`. Until `Send` exists, each `prepare` gets a new agent with all the records.

**`prepare` asks [`MayStart`](../../work-management/workflows/index.md#before-each-launch), and `operate` doesn't.** `MayStart` says no during a pause, and an attempt has to go on then. [`MayStep`](attempt.md#before-each-step) takes its place.

## Pauses, stops, and cancellation

| What happens | Change workflow | Attempt workflow |
| --- | --- | --- |
| Somebody [pauses](../../work-management/waiting.md#pauses) the change | It doesn't start anything. Verdicts and answers still arrive, and count after the pause | It goes on to its end, and also goes back if it has to |
| A [hold](../environments.md#holds) covers a target | It doesn't start an attempt there, apart from the exceptions for that hold. Steps and reviews go on | It goes on |
| Somebody stops the attempt | The change gets a pause in the name of whoever did that. After the pause, an agent looks at the targets | It takes no other step, and [doesn't go back](attempt.md#a-stop) |
| The operator stops everything, or safe mode begins | Its agents stop in the first case. It starts nothing until the operator has ended safe mode | The same as after a stop of the attempt |
| Somebody drops the change | It cancels its review and its agent, waits until both have stopped, and ends | This can't happen here, because the work service refuses it for a change with a `running` or `halfway` attempt |
| Somebody cancels the workflow itself | The next wake starts it again | It treats that as a stop of the attempt |
| The workflow fails | The next wake starts it again. It finds its state in the records | The change workflow starts it again, and it goes on from the [results](attempt.md#after-a-failure-of-the-workflow) |

A pause of a work item covers a change only if it covers each item of that change, as for a pull (proposed).

## Time limits

The [limits of work management](../../work-management/workflows/index.md#time-limits) also apply here, for example to launches. These are new, and first guesses:

| Kind of step | One try | Total for the tries |
| --- | --- | --- |
| A call to a target through its integration | 30 seconds | 10 minutes, or the step's own limit if that's shorter |
| An activity that only waits, for example for an agent | 5 minutes, with a heartbeat every 30 seconds | No limit on its tries. The launch or the step that it waits for has one |
| One look of a [check](attempt.md#checks) | 1 minute | It repeats until the check has a result, or until the step's limit |

## Gaps in the model

The workflows need more than the [change model](../index.md) has today. Each is a proposal, with its reason on the page.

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

### Gaps in work management

| Gap | Proposal |
| --- | --- |
| Which agents [may write a change](#who-writes-a-change)? | Every kind of work, as with work items. The [table of rights](../../work-management/launches.md#rights-of-each-kind) has only two kinds for it |
| Can a work item wait for a change? | Yes. A change can be a blocker of an item, and has a row among the [kinds of wait](../../work-management/waiting.md#kinds-of-wait) |
| Who writes the changes that an approved [plan](../../work-management/work-items.md#plan) contains? | The work item workflow, which then waits for them as for its pulls |
| Who has the target between the merge of [configuration files](../environments.md#configuration-files) and the change for it? | The pull has it. A free target without a hold is one more [condition for its merge](../../work-management/workflows/pull.md#conditions-for-the-merge), and the pull takes the target at that moment. After the merge, the change takes it over |
| What does the [reviewer of a change](../../work-management/workflows/review.md#inputs-for-the-reviewer) get? | The steps, what the targets looked like, what else uses them, the results of earlier attempts, and the procedure |

## Not on these pages

- **How a release gets onto each computer of an environment,** and in which order the environments of customers follow. That belongs to deployment management, a later design. For an attempt, a deployment is a step like any other.
- **Operations for [containment](../permission.md#containment).** The server does them at once, without a change. Their review belongs to the workflow for incidents.

## Open questions

1. **Does an attempt go back by itself after a stop?** The proposal is no. Whoever says stop wants nothing else to happen, and going back alters the targets too. The price is that somebody has to look at them afterward.
2. **Does a pause let a running attempt finish?** The proposal is yes, because `halfway` is worse than either end. A stop is there for everything else.
