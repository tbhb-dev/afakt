---
type: Architecture
title: Faults of the goal workflow
description: What a pause, a drop, or a failure does to the goal workflow, and its faults with their scores.
x-afakt-id: 01mb12wmhzekws1z0tbcyc2eg3
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T03:49:00Z"
tags: [afakt, work-management, workflows, architecture]
sidebar: {label: Faults, order: 9}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Faults of the goal workflow

This page says what stops the [goal workflow](index.md) and what can go wrong in it.

## Pause, cancel, and failure

The [common rules](../common-rules.md#pauses-stops-and-cancellation) apply here too:

- **A pause of a goal covers everything below it,** at any depth. The workflows of the children read it from the goal's record, so this one doesn't have to tell them.
- **A goal with an open child can't be `Dropped`.** Somebody first drops, moves, or finishes the children, and each of their workflows then stops its own agents.
- **If this workflow fails, the children go on.** They don't depend on it. The next run reads their states.

## Faults

| Fault | Effect | What shows it | Response | Score |
| --- | --- | --- | --- | --- |
| Only some of the children exist after a crash | The goal seems complete without a part of its work | They come in one transaction, so there are all or none | Write them again | 3 × 1 = 3 |
| The goal ends while a child is open | Nobody finds the open work | `FinishItem` reads the children in the same transaction | Keep the goal `Open` | 3 × 2 = 6, critical |
| A yes counts for a later result | The goal is `Done` without a judgment of what's there | The version and the results in the validation | Ask again | 3 × 2 = 6, critical |
| A child counts as delivered, because somebody closed its issue on the forge | The goal goes on without that part | A child is over only by its own state in afakt, and never by its issue | Wait for the child | 3 × 2 = 6, critical |
| A child never gets its workflow | The goal waits, and nobody works | The look every five minutes, and the limit for a next step | [Start it](../faults.md#common-faults) | 1 × 2 = 2 |
| Rounds of new children never end | Launches cost more and more | The number of failed rounds since the last answer | Ask the operator after the third | 2 × 2 = 4 |
