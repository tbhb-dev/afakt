---
type: Architecture
title: Build workflow
description: How one attempt turns an agent's work into a signed commit on a pull, with the kinds, states, and results of the workflow.
x-afakt-id: 01mazymnndeb8828bamt53en7m
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T03:49:00Z"
tags: [afakt, work-management, workflows, architecture]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Build workflow

One run of this workflow is one attempt at the code of an item, or at the fix of a pull. An agent writes the code. The workflow then checks what it left, and makes the commit, the push, and the pull itself, because [an agent never pushes](../../pulls.md#heads). Everything here is a proposal.

| | |
| --- | --- |
| Started by | The [work item workflow](../work-item/index.md) or the [pull workflow](../pull/index.md), as a child of theirs |
| Ends | With one of the [results](#results). It doesn't wait for reviews, checks, or the merge |
| Starts | One launch of [the maker](maker.md#the-maker), and a second one only to repair a draft |

These pages have the rest:

- [The maker](maker.md)
- [Activities and waits](activities.md)
- [Faults](faults.md)

## Kinds

| Kind | Started by | ID | What the agent leaves |
| --- | --- | --- | --- |
| `build` | Work item workflow | `build/ITEM/BRANCH/NUMBER` | A patch for a new pull, and the pull's title and description |
| `research` | Work item workflow | `research/ITEM/NUMBER` | A report. It becomes a pull with one file, or a comment if it's short |
| `fix` | Pull workflow | `fix/PULL/NUMBER` | A patch for the same pull, or an answer to each finding |

`BRANCH` is the ID of the target branch's record. The [number](../common-rules.md#numbers-for-attempts) says which attempt this is.

## States

![The build starts in working, after the commit and the inputs are fixed. When the maker's launch has ended, checking looks at the result. If only a draft is invalid, the build goes back to working once. With a usable patch, committing comes next. Without a patch, the build ends as explained if there are answers or a reason. A short report ends it as delivered, and nothing usable as failed. A patch over the size limit ends it as too-big. After committing comes pushing. If the branch has moved, the build is outdated. A head for an open pull ends it as delivered. For a first head, opening makes the pull, and then it's delivered too. Opening ends the build as failed if the search for the source branch finds somebody else's pull with the same name. A dashed line leads from failed to a box with the faults that can be behind it, such as a secret in the patch.](./states.d2)

| From | When | To | What the workflow does |
| --- | --- | --- | --- |
| Start | `MayStart` says yes | `working` | Fixes the start commit and the version of each input, and gives the work to the maker |
| `working` | The launch has ended | `checking` | Reads the patch and the drafts from the launch's result |
| `checking` | The patch is good, but a draft is missing or invalid | `working` | Gives the same agent the drafts alone, once, with `Send`. It ignores any change to the code from then on |
| `checking` | There's a usable patch | `committing` | Makes the commit in afakt's own copy of the repository |
| `checking` | A `fix` has no patch, but an answer to each finding or a reason outside the pull | `explained` | Stores the answers |
| `checking` | A `research` has no patch, but a [short report](#open-questions) | `delivered` | Stores the report as a comment on the item |
| `checking` | The patch is [over the limit for its size](maker.md#before-the-commit) | `too-big` | Keeps the patch with the launch, and pushes nothing |
| `checking` | None of these | `failed` | Stores the reason. [A launch that ends without its patch](../../../../faults/agent-result-incomplete.md) can end the workflow here, and so can [other faults](faults.md#faults) |
| `committing` | The commit is there | `pushing` | Pushes it |
| `pushing` | The source branch isn't where the build started | `outdated` | Pushes nothing |
| `pushing` | The pull exists | `delivered` | Records the head with its launch |
| `pushing` | It's the first head | `opening` | Opens the pull |
| `opening` | The pull is open | `delivered` | Records the pull and its head, and links the work items |
| `opening` | The search for the source branch finds [somebody else's pull with the same name](faults.md#faults) | `failed` | Refuses that pull |

## Results

| Result | What the starter does next |
| --- | --- |
| `delivered` | Nothing more, if the pull has a new head. The pull workflow goes on. After a short report, the work item workflow has the criteria verified |
| `explained` | The pull workflow opens another review with the answers, or repeats the check or the merge that failed for a reason outside |
| `too-big` | The work item workflow goes back to the plan. For a `fix`, the operator gets a question |
| `outdated` | The pull workflow looks at the head that somebody else has pushed |
| `failed` | The starter tries again with another build, and the same maker gets the work. The third failure in a row leads to a question. [Faults](faults.md#faults) can lead to this result |
| `cancelled` | Whoever stopped the agent has also paused the work. After the pause, the starter begins another build |

An agent may also end with a question, because it can't go on without the answer. In that case, the build ends as `failed` with a link to the question, and the starter waits. After the answer, the next build gives it to the same maker. This doesn't count as one of the three failures.

## Open questions

1. **Does a program run the repository's checks again before the push?** The proposal is no. It would take another workload for each build, and the forge does the same right after the push.
2. **How short is a report that fits into a comment?** The proposal is 300 words.
