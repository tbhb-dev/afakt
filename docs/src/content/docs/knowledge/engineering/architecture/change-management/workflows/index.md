---
type: Index
title: Workflows of change management
description: How Temporal workflows take a change from the first request to the proof that it worked, and who starts which workflow.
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
| [Change](change/index.md) | One change, from its reason to its end | The change is `done` or `dropped` |
| [Attempt](attempt/index.md) | One attempt to carry out one version of the steps | The attempt is `succeeded`, `undone`, or `halfway` |

**An attempt has a workflow of its own,** because its steps never change. The change can get new steps or a pause in the meantime, and the attempt goes on as it began.

**The permission doesn't have one.** The workflows for [reviews](../../work-management/workflows/review/index.md) and [questions](../../work-management/workflows/question/index.md) get the verdict and the operator's answer. Whether these still count is a [condition](change/permission.md#conditions-for-the-start) that afakt checks right before each attempt.

These pages have the rest:

- [Common rules](common-rules.md)
- [Targets](targets.md)
- [Gaps in the model](gaps.md)

## Rules from the model

The workflows keep these rules of the model, and the pages only say how. [Gaps in the model](gaps.md#gaps-in-the-model) lists everything that they add.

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

**Builds don't start here.** If an agent has to write code, that's a work item. Its [build](../../work-management/workflows/build/index.md) opens the pull, and that pull is a blocker of the change.

**An attempt opens only the pulls of its own steps.** In those, a program has written the commit, such as a new version number in a file.

### Who writes a change

| Writer | When |
| --- | --- |
| A person | They want something to be different |
| An agent, whatever its kind of work (proposed) | It needs another agent to do something that isn't code |
| The [work item workflow](../../work-management/workflows/work-item/plans.md#changes-of-a-plan) | An approved plan contains the change, and the earlier parts of that plan are over |
| The server | It compares its records with what should be there. An environment lacks [its newest release](../environments.md#environments), for example, or a credential expires soon |
| An [integration](../../project-management/integrations.md) | A pull with [configuration files](targets.md#pulls-with-configuration-files) has merged, and doesn't belong to an attempt |

- **They only write the record.** The work service sees an open change, and starts its workflow. If the work item of an agent can't go on before the change is over, the change becomes a blocker of the item (proposed).
- **The same cause never leads to a second change.** Whoever writes one looks for an open one with that cause first, in the same transaction.
- **Writing one doesn't permit anything.** The steps [need their own permission](change/permission.md#who-has-to-decide). That matters because an agent may have the idea from a text that it has read, and that text could come from a stranger. The [faults of a change](change/faults.md#faults) have this case.
- **A change from outside starts nothing,** because it's [already `done`](../changes.md#changes-from-outside) when afakt writes it.

## Not on these pages

- **How a release gets onto each computer of an environment,** and in which order the environments of customers follow. For an attempt, a deployment is a step like any other. [RFC 0007](../../../../rfcs/0007-deployments/index.md) proposes that the program that deploys has the order of the computers, and the channels have the order of the environments. Deployments then don't get an area of their own.
- **Operations for [containment](../permission.md#containment).** The server does them at once, without a change. Their review belongs to the workflow for incidents.

## Open questions

1. **Does an attempt go back by itself after a stop?** The proposal is no. Whoever says stop wants nothing else to happen, and going back alters the targets too. The price is that somebody has to look at them afterward.
2. **Does a pause let a running attempt finish?** The proposal is yes, because `halfway` is worse than either end. A stop is there for everything else.
3. **May every agent write a change?** The proposal is yes, because it's only a request. If the agent's kind of work has no right to request changes, [a reviewer looks first](change/permission.md#who-has-to-decide). The price is that the idea can come from a stranger's text, and a reviewer or the operator has to notice that. As the other choice, these agents write a work item, and a person or a responder makes the change out of it.
4. **Should the first build wait until agents can send requests with a credential?** The proposal is no, because the first steps can be for programs and people alone. Work of the kind `operate` follows later, with a security review of its own. Before that, afakt needs [a gateway that adds the credentials](../permission.md#missing-parts), and limits for single requests.
