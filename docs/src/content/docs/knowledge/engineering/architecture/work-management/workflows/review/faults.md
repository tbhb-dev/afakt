---
type: Architecture
title: Faults of the review workflow
description: What a pause, a cancellation, or a failure does to a review, and the faults of the review workflow with their scores.
x-afakt-id: 01mb12wmk5fmtssy3ra8a3gwvj
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T03:49:00Z"
tags: [afakt, work-management, workflows, architecture]
sidebar: {label: Faults, order: 9}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Faults of the review workflow

This page says what stops the [review workflow](index.md) and what can go wrong in it.

## Pause, cancel, and failure

A review has no pause of its own. If one [covers its subject](../common-rules.md#pauses-stops-and-cancellation), no reviewer starts, and one that's at work can finish. Its verdict counts after the pause. The review of a [pull of an attempt](../pull/index.md#pulls-of-an-attempt) doesn't wait for a pause. Cancelling the reviewer's task or interrupting its conversation pauses the subject. After the pause, the workflow can send another message to the same conversation. Finishing a review after task cancellation takes a new task.

- **When somebody cancels the review workflow,** it cancels the reviewer's task or interrupts its conversation. After the launch ends, it withdraws the review.
- **If this workflow fails,** the agent finishes. The review is still `Open`. Its starter then runs the workflow again, with the same ID. The new run waits until the agent has done its current work, and then has the same agent complete its verdict.

## Faults

| Fault | Effect | What shows it | Response | Score |
| --- | --- | --- | --- | --- |
| The reviewer approves something with a mistake in it | The mistake gets into the target branch | Nothing before the merge. A failed verification or an incident shows it later | The finding becomes a `Defect` | 3 × 3 = 9, critical |
| A verdict counts for a version that nobody judged | Unread code merges | `StoreVerdict` compares the versions in its transaction | Keep it, and don't count it | 3 × 2 = 6, critical |
| The reviewer helped to make the version | It overlooks its own mistakes | The second check of the author | Refuse the verdict, and choose somebody else | 3 × 2 = 6, critical |
| The maker's text gives the reviewer orders | An approval that means nothing | Nothing certain. The instructions treat the subject as data | Another review, if somebody doubts the verdict | 3 × 2 = 6, critical |
| No other provider can take the work | The version waits | The wait is past its limit | Wait, and tell somebody. Never use the maker's provider | 2 × 3 = 6, critical |
| Launches end without a verdict | Nobody has judged, and the cost grows | `CheckVerdict` | Have the same agent complete it, and ask after the third | 1 × 3 = 3 |
