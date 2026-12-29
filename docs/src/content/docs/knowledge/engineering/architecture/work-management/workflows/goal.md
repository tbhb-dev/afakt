---
type: Architecture
title: Goal workflow
description: The way of a goal from its split into children to the judgment of the result. Covers the states and moves of the workflow, its activities, waits, faults, and records.
x-afakt-id: 01mazymn9ted1azq5qdt1zasft
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T03:49:00Z"
tags: [afakt, work-management, workflows, architecture]
sidebar: {label: Goal, order: 2}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Goal workflow

A [goal](../work-items.md#goals) is a work item that its children deliver. This workflow gets the goal approved and split, and then watches the children. Last, somebody judges whether the result is what the goal was for. Everything here is a proposal.

| | |
| --- | --- |
| Started by | The [work service](index.md#who-starts-what), when a goal opens for the first time or again |
| ID | `work-item/GOAL`, the same form as for any other item |
| Ends | With the goal `done` or `dropped`, or when the item gets another type |
| Starts | Reviews of the goal and its plan, and agents for `write`, `plan`, `verify`, and `validate` |

It never starts a build, because a goal has no pulls. It doesn't start the workflows of its children either. The work service does that as soon as they exist, in the same way as for every item.

## States

![A goal starts in checking, which leads to writing and back until it has an approval. Then it's ready. When nothing holds it back, planning makes a list of children, and checking-plan has it judged. After an approval, splitting writes the children, and following waits for them. Once they're all over, verifying looks at the goal's own criteria. A failed one leads back to planning. If all hold, judging compares the result with what somebody needed. A no leads back to planning, or to writing if the goal itself was wrong. After a yes it's done, and a change below the goal leads back to following.](./goal.d2)

`checking`, `writing`, and `ready` work as [for any other item](work-item.md#states), and so do `asking` and `dropped`, which the diagram leaves out. It also leaves out the way back to `checking` after a change to the goal, because that can happen in any state. The others are different:

| State | What happens |
| --- | --- |
| `planning` | The agent for `plan` lists the children with their order. For each criterion of the goal, it says which of them serve it |
| `checking-plan` | A [review](review.md) judges whether these children are enough, and whether one of them is needless |
| `splitting` | The agent for `write` writes the children from the approved list |
| `following` | The children do the work. The workflow only watches |
| `verifying` | Programs and new agents for `verify` check the goal's own criteria |
| `judging` | Somebody compares the result with the intent |

**A goal always gets a plan** (proposed). A review of each child alone can't show that one is missing. The list is where somebody can see that.

## Moves

The first time, the workflow creates an agent for `write` and another one for `plan`. After a refusal, or after a round of `verifying` or `judging` that failed, [the same agent](index.md#who-gets-the-work) gets the work again.

| From | When | To | What the workflow does |
| --- | --- | --- | --- |
| `ready` | The blockers are over, and no yes is missing | `planning` | Starts `plan` with the goal and the needs that it serves |
| `planning` | The list is there | `checking-plan` | Opens a review |
| `checking-plan` | `changes-requested` | `planning` | Starts `plan` with the findings, for the same agent |
| `checking-plan` | `approved` | `splitting` | Starts `write` with the approved version |
| `splitting` | The launch has written the children | `following` | Stores them in one transaction |
| `following` | Every child is `done` or `dropped` | `verifying` | Checks what the criteria need |
| `following` | Somebody adds, moves, or drops a child | `following` | Reads the list again. People can change it without a new plan |
| `verifying` | A criterion failed | `planning` | Starts `plan` with the evidence, for more children |
| `verifying` | All criteria hold, and the blockers are over | `judging` | Creates an agent for `validate` |
| `judging` | The answer is yes | `done` | Stores the validation, and runs `FinishItem` |
| `judging` | The answer is no | `planning` | Stores the validation, and starts `plan` with the reason |
| `judging` | The answer is no because the goal itself was wrong | `writing` | Starts `write`, or waits for the person who wrote the goal |
| `judging` | Something below the goal changed | `following` | Withdraws the open question. An earlier yes no longer counts |
| Any | The goal's intent, description, or a criterion changed | `checking` | Withdraws an open question about the result, and opens a review of the new version. An earlier yes no longer counts. The children go on |

The moves at the start, and those to and from `asking` and `dropped`, are the ones on the [page for work items](work-item.md#moves). After the third failed round of `verifying` or `judging`, the operator gets a question. Otherwise, it could write children forever.

### Who judges the result

First, a new agent gets the intent, the needs, and a way to try the result. It had no part in the work. Then somebody has to accept its answer:

- **For a goal below another goal,** the answer is the validation. If the agent leaves the answer to a person, the goal waits for them.
- **For a goal without a parent,** it's only a recommendation. The operator gets a question, with this recommendation and the evidence, and [signs the goal off](../questions.md#sign-offs) or doesn't. That answer then becomes the validation.

Each validation has the version of the goal and the results that it's about. If the operator says no a week later, that's a newer answer to the same question. The goal opens again, and the next wake starts this workflow.

## Activities

`ReadItem`, `CheckParts`, `MayStart`, `OpenReview`, `RecordAgent`, `Ask`, `StoreVerification`, `FinishItem`, and the calls for an agent are the same [as for a work item](work-item.md#activities). Goals also have these:

| Activity | What it does | If it runs twice |
| --- | --- | --- |
| `StoreChildren` | Writes all children of one version of the plan in one transaction, each with the goal as its parent | It finds the children of that version |
| `StoreValidation` | Stores the answer, unless the goal or something below it has changed since the question | It finds the validation for that answer |

## Signals and waits

The only signal is `wake`. A change to a child, at any depth, wakes each goal above it.

| It waits for | Ends with | Limit |
| --- | --- | --- |
| A verdict on the goal or its plan | The end of the review workflow | 1 hour, or 1 day for a person |
| An agent for `plan`, `write`, `verify`, or `validate` | The result of its launch | The launch's own time limit |
| Its children | A wake after each change below it | None. Each child has limits for its own waits |
| The sign-off | A wake after the answer | 1 day |

## Pause, cancel, and failure

The [common rules](index.md#pauses-stops-and-cancellation) apply here too:

- **A pause of a goal covers everything below it,** at any depth. The workflows of the children read it from the goal's record, so this one doesn't have to tell them.
- **A goal with an open child can't be `dropped`.** Somebody first drops, moves, or finishes the children, and each of their workflows then stops its own agents.
- **If this workflow fails, the children go on.** They don't depend on it. The next run reads their states.

## Records

This workflow writes the children, the versions of the goal and its plan, and the verifications and the validation. It also writes its questions, and its reviews when it opens them. Its agents with the links to their launches come from here too, and so does the state `done`. A child's state belongs to that child's workflow, and a verdict to the [review workflow](review.md).

## Faults

| Fault | Effect | What shows it | Response | Score |
| --- | --- | --- | --- | --- |
| Only some of the children exist after a crash | The goal seems complete without a part of its work | They come in one transaction, so there are all or none | Write them again | 3 × 1 = 3 |
| The goal ends while a child is open | Nobody finds the open work | `FinishItem` reads the children in the same transaction | Keep the goal `open` | 3 × 2 = 6, critical |
| A yes counts for a later result | The goal is `done` without a judgment of what's there | The version and the results in the validation | Ask again | 3 × 2 = 6, critical |
| A child counts as delivered, because somebody closed its issue on the forge | The goal goes on without that part | A child is over only by its own state in afakt, and never by its issue | Wait for the child | 3 × 2 = 6, critical |
| A child never gets its workflow | The goal waits, and nobody works | The look every five minutes, and the limit for a next step | [Start it](index.md#common-faults) | 1 × 2 = 2 |
| Rounds of new children never end | Launches cost more and more | The number of failed rounds since the last answer | Ask the operator after the third | 2 × 2 = 4 |

## Open questions

1. **Does a small goal need a plan too?** The proposal is yes, because its list can be two lines long. Without it, nobody judges the split as a whole.
2. **What if the operator signs off a goal although a criterion doesn't hold?** The proposal is that the goal is still `open`. Somebody first changes the criterion, and that takes a new approval.
