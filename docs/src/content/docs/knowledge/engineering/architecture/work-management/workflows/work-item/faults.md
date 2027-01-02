---
type: Architecture
title: Faults of the work item workflow
description: What a pause, a drop, or a failure does to the work item workflow, and its faults with their scores.
x-afakt-id: 01mb12wmhqe3wv9rvpvjgh8nv7
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T03:49:00Z"
tags: [afakt, work-management, workflows, architecture]
sidebar: {label: Faults, order: 9}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Faults of the work item workflow

This page says what stops the [work item workflow](index.md) and what can go wrong in it.

## Pause, cancel, and failure

The [common rules](../common-rules.md#pauses-stops-and-cancellation) apply. For an item, they mean:

- **A pause** covers its reviews, builds, changes, and children too. Only a pull or a change that also belongs to another item, without a pause, goes on.
- **Nobody can drop the item** while it has an open child, pull, or change. Those have to end or move first.
- **After a failure of the workflow,** the next run reads the records and takes the state that follows from them. It doesn't need to know what the last one was doing.

## Faults

| Fault | Effect | What shows it | Response | Score |
| --- | --- | --- | --- | --- |
| A criterion counts as met with evidence from another commit or release, or from before the last change | The item is `Done`, and the product doesn't do what it says | `FinishItem` compares the commit, or those of the release, with the merges of all pulls, and the time with the end of the last change | Treat the evidence as missing | 3 × 2 = 6, critical |
| A criterion without a result counts as met | The same | `FinishItem` needs a verification for each criterion | Verify again | 3 × 2 = 6, critical |
| A criterion, a child, a pull, or a change isn't the same any more while the item finishes | The item is over with open work below it | The check and the change are one transaction | The item is still `Open`, and the workflow reads it again | 3 × 2 = 6, critical |
| A build begins for a version without an approval | An agent works for nothing, and its head can't merge | The versions in the build's result | Keep the head, and wait for the review of the new version | 1 × 3 = 3 |
| A second build works on the same item and branch | One of them is for nothing | Temporal refuses the second ID, and `MayStart` a second launch | Wait for the first one | 1 × 2 = 2 |
| The third failure doesn't count, because the workflow began again or another agent had the work | Launches go on without an end | The count comes from the database, and not from the workflow | Ask the operator | 2 × 2 = 4 |
