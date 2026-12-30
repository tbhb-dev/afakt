---
type: Architecture
title: Change workflow
description: How afakt takes one change from its reason to its end, with the states and moves of the workflow.
x-afakt-id: 01mb0a1y95efksj1dg5zbany06
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T08:07:00Z"
tags: [afakt, change-management, workflows, architecture]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Change workflow

This workflow takes one [change](../../changes.md) from `open` to `done`. It has the steps written and judged, and starts an attempt as soon as they may run. The rest is up to the [attempt workflow](../attempt/index.md). Everything here is a proposal.

| | |
| --- | --- |
| Started by | The [work service](../index.md#who-starts-what), as soon as somebody has written an open change |
| ID | `change/CHANGE`, with the ID of the change's record |
| Ends | With the change `done` or `dropped`. Neither opens again, because going back is [a new change](../../changes.md#states) |
| Starts | Agents for `prepare`, reviews of the steps, and one attempt at a time |

These pages have the rest:

- [Permission to start](permission.md)
- [Activities and waits](activities.md)
- [Faults](faults.md)

## States

![Without steps, a change starts in preparing, and otherwise in checking. A new version leads from preparing to checking, and so do answers to findings. Sometimes, the same version goes there again. Checking leads back to preparing if a part is missing or the reviewer asks for changes. After an approval, or if nobody has to decide, the change is ready. If the steps are up to the operator, deciding comes before that. A yes leads to ready, and a no to preparing. From ready, the change goes back to checking if its permission no longer counts, and to preparing if its targets look different. When the conditions hold, it's running. An attempt that ends undone or halfway leads to preparing, and one that succeeded to done. After the third problem in a row or a question, preparing leads to asking, and the answer leads back. From ready, somebody can also drop the change, which leads to dropped. A dashed line leads from there to a box with the faults that can be behind it, such as an agent that writes one change after another.](./states.d2)

| State | What happens |
| --- | --- |
| `preparing` | A program fills in a [procedure](#steps-from-a-procedure), or an agent for `prepare` writes the steps. If a person wrote them, the workflow waits for that person |
| `checking` | A program looks for missing parts and works out [who has to decide](permission.md#who-has-to-decide). If that's a reviewer or the operator, a [review](../../../work-management/workflows/review/index.md) judges this version |
| `deciding` | The operator has the [question](../../../work-management/workflows/question/index.md) whether this version may run |
| `ready` | The permission is there. The change waits for the other [conditions](permission.md#conditions-for-the-start) |
| `running` | An [attempt](../attempt/index.md) is under way |
| `asking` | The operator has a question about how to go on |

The diagram shows the way to `dropped` only from `ready`, and leaves out the way to `checking` after an edit. Both can follow any state but `running`. The moves for a version that says [`stay`](../attempt/going-back.md#after-a-halfway-attempt) are only in the table, and so is the question to a person about [a target that afakt can't read](../targets.md#targets-that-afakt-cant-read).

## Moves

| From | When | To | What the workflow does |
| --- | --- | --- | --- |
| Start | The change has no steps | `preparing` | Fills in the procedure, if the change has one. Otherwise, it starts `prepare` |
| Start | It has steps | `checking` | Runs `CheckSteps` |
| `preparing` | There's a new version, an answer to each finding, or the statement that [the same version can run again](#after-an-attempt) | `checking` | Runs `CheckSteps` |
| `preparing` | The agent gives a reason to drop the change, and no attempt of it still [has targets](../targets.md#who-has-a-target) | `dropped` | Runs `DropChange` with the reason |
| `preparing` | For the third time in a row, a launch or an attempt has failed, afakt has [refused the agent](../common-rules.md#agents), a reviewer has asked for changes, or the targets looked different | `asking` | Asks the operator. The question has the three reasons and a recommendation |
| `preparing` | The agent can't go on without an answer, such as what [a target that afakt can't read](../targets.md#targets-that-afakt-cant-read) looks like | `asking` | Waits for the answer to the agent's question |
| `asking` | An answer is there | `preparing` | Starts `prepare` with the question and the answer. If the question was about the third failure in a row, the count starts again |
| `checking` | A part is missing, or the verdict is `ChangesRequested` | `preparing` | Starts `prepare` with the missing parts or the findings. If a person wrote the steps, it waits for them instead |
| `checking` | Nobody has to decide, or a reviewer has to and the verdict is `Approved` | `ready` | Works out the conditions |
| `checking` | The steps are up to the operator, and the verdict is `Approved` | `deciding` | Asks the operator, with the steps, the verdict, and a recommendation. If a yes for this version still counts, it goes straight on to `ready` |
| `deciding` | The answer is yes | `ready` | Works out the conditions |
| `deciding` | The answer is no | `preparing` | Starts `prepare` with the operator's words |
| `ready` | Only a look at a target without an integration is missing | `ready` | Asks a person for their [observation](../targets.md#targets-that-afakt-cant-read) |
| `ready` | A target no longer looks as it did for this version | `preparing` | Fills in the procedure again, or starts `prepare` with the difference |
| `ready` | The permission [no longer counts](permission.md#how-long-a-permission-counts) | `checking` | Runs `CheckSteps` |
| `ready` | All conditions hold, and the version doesn't say `stay` | `running` | Runs `StartAttempt`, and then starts the attempt workflow |
| `ready` | The version says [`stay`](../attempt/going-back.md#after-a-halfway-attempt), and each of its checks passes | `dropped` | Runs `DropChange`, which also frees the targets of the `halfway` attempt |
| `ready` | The version says `stay`, and a check fails or runs out of time | `preparing` | Starts `prepare` with the result |
| `running` | The attempt has `succeeded` | `done` | Runs `FinishChange` |
| `running` | The attempt is `undone` or `halfway` | `preparing` | Starts `prepare` with [the results](#after-an-attempt) |
| Any but `running` | Somebody edits the reason, the targets, or the steps | `checking`, or `preparing` if there are no steps | The old review ends as `Outdated`, and a question about the old version as `Withdrawn`. With a new target, the next `prepare` gets [a new agent](../common-rules.md#agents) |
| Any but `running` | Somebody drops the change, or [a newer release](permission.md#newer-releases) takes its place. No attempt of it still has targets | `dropped` | Cancels its review and its agent, and waits until both have stopped. Then it runs `DropChange`. [Faults](faults.md#faults) can end the workflow here |

**An edit during an attempt doesn't change that attempt.** It carries out the version that it started with. If the attempt fails, the edited version is the one that counts.

### Steps from a procedure

If the change follows a [procedure](../../permission.md#routine-procedures), `FillProcedure` writes the steps with the values for these targets, and nobody has to think about them. An agent for `prepare` only starts if the procedure doesn't fit, and then takes it as a draft. As soon as somebody edits a step, the version doesn't follow the procedure any more, and needs a reviewer.

If a version from a procedure needs a review, whoever wrote the procedure counts as its author.

### Steps after a merge

After a merge with [configuration files](../../environments.md#configuration-files), the integration writes the change together with its only step, which is to apply that commit. The verdict on the head counts for this version. If the pull needed a yes, that came before the merge and counts too. From `checking`, it goes straight to `ready`.

At that moment, the change also gets the target from the pull. If its attempt has to go back later, that attempt opens the pull that corrects the files. Neither that one nor any other [pull of an attempt](../targets.md#pulls-with-configuration-files) leads to a new change.

### After an attempt

The agent for `prepare` gets the result of each step, with its evidence. It leaves one of these:

| Result | When |
| --- | --- |
| A new version | The steps were wrong, or the targets look different now |
| The statement that the same version can run again | The cause was outside the change, and it's over. The agent says which one |
| A reason to drop the change | It can't work. A release has a defect, for example, and the agent has written a `Defect` for it |

After a `halfway` attempt, the agent looks at the targets before anything else. If afakt can't read one of them, it asks a person. Only a new version can follow then, as [the attempt page](../attempt/going-back.md#after-a-halfway-attempt) says. When that one starts, it [takes the targets over](../targets.md#who-has-a-target).

An attempt doesn't count as failed if somebody stopped it, if [a known fault](../../../work-management/waiting.md#kinds-of-wait) explains the failure, or if its steps were there to lead back.

## Open questions

1. **Does the operator's yes cover a second attempt?** The proposal is no, once a step that's up to them has begun. Before that, the same yes still counts.
2. **Does a change from any agent need a reviewer, even if it's routine or its targets are disposable?** The proposal is yes, unless its kind of work has the right to request changes. The price is the time of one review for each.
3. **Who may mark an environment as disposable?** The proposal is only the operator, because nobody has to agree to a change there afterward.
4. **Is it enough that an agent says the same version can run again?** The proposal is yes. The version has its permission already, and the third failure leads to a question.
