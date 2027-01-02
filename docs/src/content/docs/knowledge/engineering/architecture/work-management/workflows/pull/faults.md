---
type: Architecture
title: Faults of the pull workflow
description: What a pause, a stop, or a failure does to an open pull, and the faults of the pull workflow with their scores.
x-afakt-id: 01mb12wmjsftbvs7bc8hyr99a5
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T03:49:00Z"
tags: [afakt, work-management, workflows, architecture]
sidebar: {label: Faults, order: 9}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Faults of the pull workflow

This page says what stops the [pull workflow](index.md) and what can go wrong in it.

## Pauses and stops

The [common rules](../common-rules.md#pauses-stops-and-cancellation) apply. The pull has a part that runs outside afakt, so there's more to do:

- **A pause** takes back afakt's check, and takes the pull out of the queue. That merge ends as `Withdrawn`. After the pause, the workflow works out the conditions again and switches automatic merging on, if the forge has dropped it. A [pull of an attempt](index.md#pulls-of-an-attempt) goes on during a pause.
- **A stop of everything** has to do the same for each open pull, and not only for those in the queue. Suppose that an approved pull still waits for a slow check. It would otherwise merge in the middle of the stop. If the forge is down, the command can't promise anything, so it lists these pulls and tries until it works.
- **A cancellation** is rare here, because only the end of the pull or the removal of its integration stops the work. Its review and its fix then end too, except for the review of a pull that merged without an approval.
- **After a failure of the workflow,** the forge still has the last value of the check. If a condition changes in that time, the next run takes the check back. The look at everything open also starts a run for a merged pull that still lacks its verdict, the `Defect` from it, or the new approval that a release waits for.

## Faults

| Fault | Effect | What shows it | Response | Score |
| --- | --- | --- | --- | --- |
| afakt's check still passes after an approval stopped counting | Code without an approval merges | `CompareMerge` after the merge | Tell the operator, [record what was missing](../../pulls.md#merges), and [have the merged head reviewed](index.md#moves) | 3 × 2 = 6, critical |
| The forge doesn't answer during a stop or a pause | A pull merges that the operator wanted to hold | The open `LeaveQueue` or `ReportCheck` | Show the pull to the operator, and try until it works | 3 × 2 = 6, critical |
| The branch rules don't require afakt's check | Every pull merges without a review | A comparison of the rules when a repository joins the project, once a day, and with each comparison for a target branch with an open pull | Leave automatic merging off in that repository, and ask the operator to correct the rules | 3 × 2 = 6, critical |
| A check never reports | The pull waits | The check is still `Expected` after an hour | Have it repeated once, and then tell somebody | 1 × 3 = 3 |
| The forge has switched automatic merging off | An approved pull doesn't merge, and the screen doesn't say why | Each `ReadPull` | Switch it on again | 1 × 3 = 3 |
| A second fix works on the same head | One of them can't push | Temporal refuses the second ID | Wait for the first one | 1 × 2 = 2 |
| The queue drops a pull without a cause | The workflow waits for a merge that won't come | The next read of the forge | Record the merge as `Failed`, and look for a conflict with what merged in the meantime | 1 × 3 = 3 |
