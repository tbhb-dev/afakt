---
type: Architecture
title: Work item workflow
description: How afakt takes one work item from its text to its end, with the states and moves of the workflow.
x-afakt-id: 01mazymmvtfvv8s29qcxg6pes8
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T03:49:00Z"
tags: [afakt, work-management, workflows, architecture]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Work item workflow

This workflow takes one [work item](../../work-items.md) from `open` to `done`. It gets the item checked and planned, and starts the builds. It also writes the [changes](plans.md#changes-of-a-plan) of the plan. Once the pulls and changes are over, it has every criterion verified. Goals have [a workflow of their own](../goal/index.md). Everything here is a proposal.

| | |
| --- | --- |
| Started by | The [work service](../index.md#who-starts-what), when an item opens for the first time or again |
| ID | `work-item/ITEM`, with the ID of the item. A goal has the same form |
| Ends | With the item `done` or `dropped`. If its type becomes `goal`, this workflow ends too, and the next wake starts the other one |
| Starts | Reviews of the item and its plan, builds, and agents for `write`, `plan`, and `verify` |

These pages have the rest:

- [Plans](plans.md)
- [Actions and verification](verification.md)
- [Activities and waits](activities.md)
- [Faults](faults.md)

## States

![An item starts in checking. After the verdict changes-requested, or if parts are missing, it goes to writing, and back to checking with a new version. After an approval it's ready. From there it goes to planning if it needs a plan, and otherwise straight to delivering. If a person has to do something in place of a build, it goes from ready to verifying once they have. A new version of the plan goes to checking-plan, which leads back to planning or on to delivering. If the approved plan lists children, writing comes first, and then delivering. A build that's too big leads from delivering back to planning. Once the pulls, changes, and children are over, verifying follows. A failed criterion leads back to delivering, or to planning if the plan has changes. When the conditions hold, the item is done.](./states.d2)

| State | What happens |
| --- | --- |
| `checking` | A program looks for missing parts, and then a [review](../review/index.md) judges the item's current version |
| `writing` | The agent for `write` corrects the item, or says why a finding is wrong. It also writes the children of an approved plan |
| `ready` | The item has its approval. It may still wait for a blocker or for the operator's yes |
| `planning` | The agent for `plan` writes a version of the plan |
| `checking-plan` | A review judges that version |
| `delivering` | Builds run, or pulls, changes, or children are open |
| `verifying` | Programs and new agents for `verify` look at the merged result, the release with it, the targets of the changes, or [what a person did](verification.md#a-persons-action) |
| `asking` | The work waits for the answer to a [question](../question/index.md). It isn't in the diagram, because each state can lead there and back. That's also where the item is while [a person acts](verification.md#a-persons-action) |

The diagram also leaves out `dropped` and the way back to `checking` after a change to the item. Both can follow any state.

An item without an intent or criteria goes to `writing` at once (proposed). An agent as its reviewer would only say what a program already knows. If the text comes from a stranger, nothing starts until somebody with access [accepts it](../../../project-management/integrations.md#edits-from-outside).

## Moves

“Starts `write`” and “starts `plan`” mean a new agent only the first time. After that, and so after each refusal, [the same agent](../agents.md#who-gets-the-work) gets the work with `Send`.

| From | When | To | What the workflow does |
| --- | --- | --- | --- |
| Start | The item is open | `checking` | Runs `CheckParts`, and opens a review if nothing is missing |
| `checking` | A part is missing, or the verdict is `changes-requested` | `writing` | Starts `write` with the missing parts or the findings. If a person wrote the item, it waits for them instead |
| `checking` | The verdict is `approved` | `ready` | Waits for blockers and for a yes, if the item needs them |
| `writing` | There's a new version, or an answer to each finding | `checking` | Opens the next review |
| `writing` | The launch wrote the children of the approved plan | `delivering` | Leaves them to their own workflows |
| `ready` | The item has no more waits, and needs a plan | `planning` | Starts `plan` with the item, its requirements, and the known faults of its systems |
| `ready` | The item has no more waits and doesn't need a plan. Its result is code or a report | `delivering` | Starts one build |
| `ready` | The item has no more waits, and its result is [a person's action](verification.md#a-persons-action) | `asking` | Asks the person to do it |
| `planning` | There's a version | `checking-plan` | Opens a review of the plan |
| `planning` | The plan says that the work costs more than it gains | `asking` | Asks the operator, with that as the recommendation |
| `checking-plan` | `changes-requested` | `planning` | Starts `plan` with the findings, for the same agent |
| `checking-plan` | `approved`, and the plan lists children | `writing` | Starts `write` with the approved version |
| `checking-plan` | `approved`, and the plan lists pulls, [changes](plans.md#changes-of-a-plan), or both | `delivering` | Starts the builds that can begin, and writes the changes that can. If the plan has changed, each build gets a new maker |
| `delivering` | A pull that others need has merged, or a change that others need is `done` | `delivering` | Starts the next builds of the plan, and writes its next changes |
| `delivering` | A build ended as [`too-big`](../build/index.md#results) | `planning` | Starts `plan` with the measured size |
| `delivering` | Somebody closed a pull without a merge, or a change of the plan was `dropped` and no other one replaces it | `asking` | Gives the operator the choice between another build or change, another plan, and dropping the item |
| `delivering` | Every pull and every change of the plan is over, and so is every child, or a short report is there | `verifying` | Starts what the criteria need |
| `verifying` | A verification of code or of a report failed, and the item has no changes | `delivering` | Starts a build with the evidence of the failure, for the same maker |
| `verifying` | A verification failed, and the item has changes | `planning` | Starts `plan` with the evidence of the failure |
| `verifying` | A verification of [a person's action](verification.md#a-persons-action) failed | `asking` | Asks the person again, with the evidence of the failure |
| `verifying` | All [conditions for done](../../work-items.md#conditions-for-done) hold | `done` | Runs `FinishItem` |
| Any | The intent, the description, or a criterion changed | `checking` | Opens a review of the new version. Builds that run already can finish |
| Any | The same kind of launch failed three times, whichever agents had them, or a review asked for changes a third time | `asking` | Asks the operator, with a recommendation |
| `asking` | The person says that they've done [their part](verification.md#a-persons-action) | `verifying` | Has the criteria verified, with the answer as the evidence |
| `asking` | They give any other answer to that request | `writing` | Starts `write` with the answer |
| `asking` | An answer to another question is there | The state before | Goes on with the question and the answer among the inputs. An agent that asked gets them itself, with `Send` |
| Any | Somebody drops the item | `dropped` | Cancels its builds and reviews, and waits until their agents have stopped |

**Children only come from an approved plan** (proposed). After a refused review, `write` corrects the item and nothing else, because the item could otherwise get to `delivering` without an approval. If it's too big, its new version says that it needs a plan.

## Open questions

1. **Does afakt build again by itself after somebody closed a pull?** The proposal is no. Whoever closed it had a reason, and a new build would ignore it.
2. **Can a verification of the head save time?** The proposal is no. It would show problems earlier, but only the merged result counts.
