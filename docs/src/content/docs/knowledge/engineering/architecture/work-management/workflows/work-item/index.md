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

This workflow takes one [work item](../../work-items.md) from `Open` to `Done`. It gets the item checked and planned, and starts the builds. It also writes the [changes](plans.md#changes-of-a-plan) of the plan. Once the pulls and changes are over, it has every criterion verified. Goals have [a workflow of their own](../goal/index.md). Everything here is a proposal.

| | |
| --- | --- |
| Started by | The [work service](../index.md#who-starts-what), when an item opens for the first time or again |
| ID | `work-item/ITEM`, with the ID of the item. A goal has the same form |
| Ends | With the item `Done` or `Dropped`. If its type becomes `Goal`, this workflow ends too, and the next wake starts the other one |
| Starts | Reviews of the item and its plan, builds, and agents for `Write`, `Plan`, and `Verify` |

These pages have the rest:

- [Plans](plans.md)
- [Actions and verification](verification.md)
- [Activities and waits](activities.md)
- [Faults](faults.md)

## States

![An item starts in Checking. After the verdict ChangesRequested, or if parts are missing, it goes to Writing, and back to Checking with a new version. After an approval it's Ready. From there it goes to Planning if it needs a plan, and otherwise straight to Delivering. If a person has to do something in place of a build, it goes from Ready to Verifying once they have. A new version of the plan goes to CheckingPlan, which leads back to Planning or on to Delivering. If the approved plan lists children, Writing comes first, and then Delivering. A build that's too big leads from Delivering back to Planning. Once the pulls, changes, and children are over, Verifying follows. A failed criterion leads back to Delivering, or to Planning if the plan has changes. When the conditions hold, the item is Done.](./states.d2)

| State | What happens |
| --- | --- |
| `Checking` | A program looks for missing parts, and then a [review](../review/index.md) judges the item's current version |
| `Writing` | The agent for `Write` corrects the item, or says why a finding is wrong. It also writes the children of an approved plan |
| `Ready` | The item has its approval. It may still wait for a blocker or for the operator's yes |
| `Planning` | The agent for `Plan` writes a version of the plan |
| `CheckingPlan` | A review judges that version |
| `Delivering` | Builds run, or pulls, changes, or children are open |
| `Verifying` | Programs and new agents for `Verify` look at the merged result, the release with it, the targets of the changes, or [what a person did](verification.md#a-persons-action) |
| `Asking` | The work waits for the answer to a [question](../question/index.md). It isn't in the diagram, because each state can lead there and back. That's also where the item is while [a person acts](verification.md#a-persons-action) |

The diagram also leaves out `Dropped` and the way back to `Checking` after a change to the item. Both can follow any state.

An item without an intent or criteria goes to `Writing` at once (proposed). An agent as its reviewer would only say what a program already knows. If the text comes from a stranger, nothing starts until somebody with access [accepts it](../../../project-management/integrations.md#edits-from-outside).

## Moves

“Starts `Write`” and “starts `Plan`” mean a new agent only the first time. After that, and so after each refusal, [the same agent](../agents.md#who-gets-the-work) gets the work with `Send`.

| From | When | To | What the workflow does |
| --- | --- | --- | --- |
| Start | The item is open | `Checking` | Runs `CheckParts`, and opens a review if nothing is missing |
| `Checking` | A part is missing, or the verdict is `ChangesRequested` | `Writing` | Starts `Write` with the missing parts or the findings. If a person wrote the item, it waits for them instead |
| `Checking` | The verdict is `Approved` | `Ready` | Waits for blockers and for a yes, if the item needs them |
| `Writing` | There's a new version, or an answer to each finding | `Checking` | Opens the next review |
| `Writing` | The launch wrote the children of the approved plan | `Delivering` | Leaves them to their own workflows |
| `Ready` | The item has no more waits, and needs a plan | `Planning` | Starts `Plan` with the item, its requirements, and the known faults of its systems |
| `Ready` | The item has no more waits and doesn't need a plan. Its result is code or a report | `Delivering` | Starts one build |
| `Ready` | The item has no more waits, and its result is [a person's action](verification.md#a-persons-action) | `Asking` | Asks the person to do it |
| `Planning` | There's a version | `CheckingPlan` | Opens a review of the plan |
| `Planning` | The plan says that the work costs more than it gains | `Asking` | Asks the operator, with that as the recommendation |
| `CheckingPlan` | `ChangesRequested` | `Planning` | Starts `Plan` with the findings, for the same agent |
| `CheckingPlan` | `Approved`, and the plan lists children | `Writing` | Starts `Write` with the approved version |
| `CheckingPlan` | `Approved`, and the plan lists pulls, [changes](plans.md#changes-of-a-plan), or both | `Delivering` | Starts the builds that can begin, and writes the changes that can. If the plan has changed, each build gets a new maker |
| `Delivering` | A pull that others need has merged, or a change that others need is `done` | `Delivering` | Starts the next builds of the plan, and writes its next changes |
| `Delivering` | A build ended as [`TooBig`](../build/index.md#results) | `Planning` | Starts `Plan` with the measured size |
| `Delivering` | Somebody closed a pull without a merge, or a change of the plan was `dropped` and no other one replaces it | `Asking` | Gives the operator the choice between another build or change, another plan, and dropping the item |
| `Delivering` | Every pull and every change of the plan is over, and so is every child, or a short report is there | `Verifying` | Starts what the criteria need |
| `Verifying` | A verification of code or of a report failed, and the item has no changes | `Delivering` | Starts a build with the evidence of the failure, for the same maker |
| `Verifying` | A verification failed, and the item has changes | `Planning` | Starts `Plan` with the evidence of the failure |
| `Verifying` | A verification of [a person's action](verification.md#a-persons-action) failed | `Asking` | Asks the person again, with the evidence of the failure |
| `Verifying` | All [conditions for done](../../work-items.md#conditions-for-done) hold | `Done` | Runs `FinishItem` |
| Any | The intent, the description, or a criterion changed | `Checking` | Opens a review of the new version. Builds that run already can finish |
| Any | The same kind of launch failed three times, whichever agents had them, or a review asked for changes a third time | `Asking` | Asks the operator, with a recommendation |
| `Asking` | The person says that they've done [their part](verification.md#a-persons-action) | `Verifying` | Has the criteria verified, with the answer as the evidence |
| `Asking` | They give any other answer to that request | `Writing` | Starts `Write` with the answer |
| `Asking` | An answer to another question is there | The state before | Goes on with the question and the answer among the inputs. An agent that asked gets them itself, with `Send` |
| Any | Somebody drops the item | `Dropped` | Cancels its builds and reviews, and waits until their agents have stopped |

**Children only come from an approved plan** (proposed). After a refused review, `Write` corrects the item and nothing else, because the item could otherwise get to `Delivering` without an approval. If it's too big, its new version says that it needs a plan.

## Open questions

1. **Does afakt build again by itself after somebody closed a pull?** The proposal is no. Whoever closed it had a reason, and a new build would ignore it.
2. **Can a verification of the head save time?** The proposal is no. It would show problems earlier, but only the merged result counts.
