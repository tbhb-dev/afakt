---
type: Architecture
title: Faults of the comparison workflow
description: What a pause, a stop, or a failure does to the comparison workflow, and its faults with their scores.
x-afakt-id: 01mb12wmpcfxms03157csx0344
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T07:08:38Z"
tags: [afakt, project-management, integrations, workflows, architecture]
sidebar: {label: Faults, order: 9}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Faults of the comparison workflow

This page says what stops the [comparison workflow](index.md) and what can go wrong in it.

## Pause, stop, and failure

As [the common rules](../common-rules.md#pauses-stops-and-cancellation) say, it goes on during a pause and in safe mode. What if the workflow fails? The next run finds the cursors, and begins with the repository that has waited longest.

## Faults

| Fault | Effect | What shows it | Response | Score |
| --- | --- | --- | --- | --- |
| The cursor moves although a change is missing | afakt never hears about it, unless the record is open or changes again | A test for each way to fail between the list and the entries | The cursor and the entries are one transaction | 3 × 1 = 3 |
| No comparison finishes for an hour | Records get out of date | The time of the last one | Raise [the alarm](../../../work-management/faults.md#alarms), if the forge answers and the integration has a repository | 2 × 2 = 4 |
| A comparison and its reads take longer than 5 minutes | A missed change comes in after the 15 minutes | Both times in the record | Show it with the integration | 1 × 2 = 2 |
| Webhooks have stopped, and nobody notices | Each change arrives up to 15 minutes late | Changes older than 5 minutes that came without an event | Count them for the [alarm of the receiver](../../../github-webhooks/receiving.md#faults) | 1 × 3 = 3 |
| Somebody has removed the rule that requires afakt's check | Pulls could merge without a review | `ReadRules`, at the next comparison if a pull for that branch is open, and else up to a day later | Ask the operator. Until the next look, only `CompareMerge` [finds such a merge](../../../work-management/workflows/pull/faults.md#faults) | 3 × 2 = 6, critical |
