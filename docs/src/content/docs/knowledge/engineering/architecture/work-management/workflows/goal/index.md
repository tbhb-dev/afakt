---
type: Architecture
title: Goal workflow
description: How afakt takes one goal from its text to the judgment of its result, with the states and moves of the workflow.
x-afakt-id: 01mazymn9ted1azq5qdt1zasft
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T03:49:00Z"
tags: [afakt, work-management, workflows, architecture]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Goal workflow

A [goal](../../work-items.md#goals) is a work item that its children deliver. This workflow gets the goal approved and split, and then watches the children. Last, somebody judges whether the result is what the goal was for. Everything here is a proposal.

| | |
| --- | --- |
| Started by | The [work service](../index.md#who-starts-what), when a goal opens for the first time or again |
| ID | `work-item/GOAL`, the same form as for any other item |
| Ends | With the goal `done` or `dropped`, or when the item gets another type |
| Starts | Reviews of the goal and its plan, and agents for `write`, `plan`, `verify`, and `validate` |

It never starts a build, because a goal has no pulls. It doesn't start the workflows of its children either. The work service does that as soon as they exist, in the same way as for every item.

These pages have the rest:

- [Activities and waits](activities.md)
- [Faults](faults.md)

## States

![A goal starts in checking, which leads to writing and back until it has an approval. Then it's ready. When nothing holds it back, planning makes a list of children, and checking-plan has it judged. After an approval, splitting writes the children, and following waits for them. Once they're all over, verifying looks at the goal's own criteria. A failed one leads back to planning. If all hold, judging compares the result with what somebody needed. A no leads back to planning, or to writing if the goal itself was wrong. After a yes it's done, and a change below the goal leads back to following.](./states.d2)

`checking`, `writing`, and `ready` work as [for any other item](../work-item/index.md#states), and so do `asking` and `dropped`, which the diagram leaves out. It also leaves out the way back to `checking` after a change to the goal, because that can happen in any state. The others are different:

| State | What happens |
| --- | --- |
| `planning` | The agent for `plan` lists the children with their order. For each criterion of the goal, it says which of them serve it |
| `checking-plan` | A [review](../review/index.md) judges whether these children are enough, and whether one of them is needless |
| `splitting` | The agent for `write` writes the children from the approved list |
| `following` | The children do the work. The workflow only watches |
| `verifying` | Programs and new agents for `verify` check the goal's own criteria |
| `judging` | Somebody compares the result with the intent |

**A goal always gets a plan** (proposed). A review of each child alone can't show that one is missing. The list is where somebody can see that.

## Moves

The first time, the workflow creates an agent for `write` and another one for `plan`. After a refusal, or after a round of `verifying` or `judging` that failed, [the same agent](../agents.md#who-gets-the-work) gets the work again.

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

The moves at the start, and those to and from `asking` and `dropped`, are the ones on the [page for work items](../work-item/index.md#moves). After the third failed round of `verifying` or `judging`, the operator gets a question. Otherwise, it could write children forever.

### Who judges the result

First, a new agent gets the intent, the needs, and a way to try the result. It had no part in the work. Then somebody has to accept its answer:

- **For a goal below another goal,** the answer is the validation. If the agent leaves the answer to a person, the goal waits for them.
- **For a goal without a parent,** it's only a recommendation. The operator gets a question, with this recommendation and the evidence, and [signs the goal off](../../questions.md#sign-offs) or doesn't. That answer then becomes the validation.

Each validation has the version of the goal and the results that it's about. If the operator says no a week later, that's a newer answer to the same question. The goal opens again, and the next wake starts this workflow.

## Open questions

1. **Does a small goal need a plan too?** The proposal is yes, because its list can be two lines long. Without it, nobody judges the split as a whole.
2. **What if the operator signs off a goal although a criterion doesn't hold?** The proposal is that the goal is still `open`. Somebody first changes the criterion, and that takes a new approval.
