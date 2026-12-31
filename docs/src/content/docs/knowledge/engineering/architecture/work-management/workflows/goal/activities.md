---
type: Architecture
title: Activities and waits of the goal workflow
description: What the goal workflow calls, what it waits for, and which records it writes.
x-afakt-id: 01mb12wmhvfsx9h3gp9p3zygzj
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T03:49:00Z"
tags: [afakt, work-management, workflows, architecture]
sidebar: {label: Activities and waits, order: 8}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Activities and waits of the goal workflow

This page lists what the [goal workflow](index.md) calls, what it waits for, and which records it writes.

## Activities

`ReadItem`, `CheckParts`, `MayStart`, `OpenReview`, `RecordAgent`, `Ask`, `StoreVerification`, `FinishItem`, and the calls for an agent are the same [as for a work item](../work-item/activities.md#activities). Goals also have these:

| Activity | What it does | If it runs twice |
| --- | --- | --- |
| `StoreChildren` | Writes all children of one version of the plan in one transaction, each with the goal as its parent | It finds the children of that version |
| `StoreValidation` | Stores the answer, unless the goal or something below it has changed since the question | It finds the validation for that answer |

## Signals and waits

The only signal is `wake`. A change to a child, at any depth, wakes each goal above it.

| It waits for | Ends with | Limit |
| --- | --- | --- |
| A verdict on the goal or its plan | The end of the review workflow | 1 hour, or 1 day for a person |
| An agent for `Plan`, `Write`, `Verify`, or `Validate` | The result of its launch | The launch's own time limit, which counts only [after a worker has claimed the workload](../../../agents/workflows/agent-dispatcher/activities.md#activities). Before that, [1 hour for a place](../../waiting.md#kinds-of-wait), and then afakt tells somebody |
| Its children | A wake after each change below it | None. Each child has limits for its own waits |
| The sign-off | A wake after the answer | 1 day |

## Records

This workflow writes the children, the versions of the goal and its plan, and the verifications and the validation. It also writes its questions, and its reviews when it opens them. Its agents with the links to their launches come from here too, and so does the state `Done`. A child's state belongs to that child's workflow, and a verdict to the [review workflow](../review/index.md).
