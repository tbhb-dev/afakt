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
| Ends | With the goal `Done` or `Dropped`, or when the item gets another type |
| Starts | Reviews of the goal and its plan, and agents for `Write`, `Plan`, `Verify`, and `Validate` |

It never starts a build, because a goal has no pulls. It doesn't start the workflows of its children either. The work service does that as soon as they exist, in the same way as for every item.

These pages have the rest:

- [Activities and waits](activities.md)
- [Faults](faults.md)

## States

![A goal starts in Checking, which leads to Writing and back until it has an approval. Then it's Ready. When nothing holds it back, Planning makes a list of children, and CheckingPlan has it judged. After an approval, Splitting writes the children, and Following waits for them. Once they're all over, Verifying looks at the goal's own criteria. A failed one leads back to Planning. If all hold, Judging compares the result with what somebody needed. A no leads back to Planning, or to Writing if the goal itself was wrong. After a yes it's Done, and a change below the goal leads back to Following.](./states.d2)

`Checking`, `Writing`, and `Ready` work as [for any other item](../work-item/index.md#states), and so do `Asking` and `Dropped`, which the diagram leaves out. It also leaves out the way back to `Checking` after a change to the goal, because that can happen in any state. The others are different:

| State | What happens |
| --- | --- |
| `Planning` | The agent for `Plan` lists the children with their order. For each criterion of the goal, it says which of them serve it |
| `CheckingPlan` | A [review](../review/index.md) judges whether these children are enough, and whether one of them is needless |
| `Splitting` | The agent for `Write` writes the children from the approved list |
| `Following` | The children do the work. The workflow only watches |
| `Verifying` | Programs and new agents for `Verify` check the goal's own criteria |
| `Judging` | Somebody compares the result with the intent |

**A goal always gets a plan** (proposed). A review of each child alone can't show that one is missing. The list is where somebody can see that.

## Moves

The first time, the workflow creates an agent for `Write` and another one for `Plan`. After a refusal, or after a round of `Verifying` or `Judging` that failed, [the same agent](../agents.md#who-gets-the-work) gets the work again.

| From | When | To | What the workflow does |
| --- | --- | --- | --- |
| `Ready` | The blockers are over, and no yes is missing | `Planning` | Starts `Plan` with the goal and the needs that it serves |
| `Planning` | The list is there | `CheckingPlan` | Opens a review |
| `CheckingPlan` | `ChangesRequested` | `Planning` | Starts `Plan` with the findings, for the same agent |
| `CheckingPlan` | `Approved` | `Splitting` | Starts `Write` with the approved version |
| `Splitting` | The launch has written the children | `Following` | Stores them in one transaction |
| `Following` | Every child is `Done` or `Dropped` | `Verifying` | Checks what the criteria need |
| `Following` | Somebody adds, moves, or drops a child | `Following` | Reads the list again. People can change it without a new plan |
| `Verifying` | A criterion failed | `Planning` | Starts `Plan` with the evidence, for more children |
| `Verifying` | All criteria hold, and the blockers are over | `Judging` | Creates an agent for `Validate` |
| `Judging` | The answer is yes | `Done` | Stores the validation, and runs `FinishItem` |
| `Judging` | The answer is no | `Planning` | Stores the validation, and starts `Plan` with the reason |
| `Judging` | The answer is no because the goal itself was wrong | `Writing` | Starts `Write`, or waits for the person who wrote the goal |
| `Judging` | Something below the goal changed | `Following` | Withdraws the open question. An earlier yes no longer counts |
| Any | The goal's intent, description, or a criterion changed | `Checking` | Withdraws an open question about the result, and opens a review of the new version. An earlier yes no longer counts. The children go on |

The moves at the start, and those to and from `Asking` and `Dropped`, are the ones on the [page for work items](../work-item/index.md#moves). After the third failed round of `Verifying` or `Judging`, the operator gets a question. Otherwise, it could write children forever.

### Who judges the result

First, a new agent gets the intent, the needs, and a way to try the result. It had no part in the work. Then somebody has to accept its answer:

- **For a goal below another goal,** the answer is the validation. If the agent leaves the answer to a person, the goal waits for them.
- **For a goal without a parent,** it's only a recommendation. The operator gets a question, with this recommendation and the evidence, and [signs the goal off](../../questions.md#sign-offs) or doesn't. That answer then becomes the validation.

Each validation has the version of the goal and the results that it's about. If the operator says no a week later, that's a newer answer to the same question. The goal opens again, and the next wake starts this workflow.

## Open questions

1. **Does a small goal need a plan too?** The proposal is yes, because its list can be two lines long. Without it, nobody judges the split as a whole.
2. **What if the operator signs off a goal although a criterion doesn't hold?** The proposal is that the goal is still `Open`. Somebody first changes the criterion, and that takes a new approval.
