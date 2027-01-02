---
type: Architecture
title: Activities and waits of the pull workflow
description: What the pull workflow calls, what it waits for, and which records it writes.
x-afakt-id: 01mb12wmjnftwb6kffz4qrvvtf
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T03:49:00Z"
tags: [afakt, work-management, workflows, architecture]
sidebar: {label: Activities and waits, order: 8}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Activities and waits of the pull workflow

This page lists what the [pull workflow](index.md) calls, what it waits for, and which records it writes.

## Activities

| Activity | What it does | If it runs twice |
| --- | --- | --- |
| `ReadPull` | Reads the pull with its head, maker, checks, verdicts, merges, items, and blockers. For a pull without an item, it also reads the [request](../build/index.md#the-record-of-a-build) of its build. It also reads the link to an attempt, and the targets of its configuration files with their holds. Before a step on the forge, it reads the forge as well | It only reads |
| `MayStart`, `OpenReview`, `Ask` | The same as [for a work item](../work-item/activities.md#activities) | |
| `SetAutomaticMerge` | Switches merging by the forge on | It's on already |
| `ReportCheck` | Sets afakt's check on the head to what the conditions say | The check has that value already |
| `LeaveQueue` | Takes the pull out of the merge queue | It isn't in the queue any more |
| `RepeatCheck` | Asks the forge to run a check of the pull's own head again on the same commit | It finds the run that's under way |
| `MergeTarget` | Merges the target branch into the source branch, with a signed commit | The head contains that commit already |
| `TakeTargets` | Checks the [conditions](merges.md#conditions-for-the-merge) again, and gives the pull all its targets or none, in one transaction | The pull has them already |
| `FreeTargets` | Frees the targets of a pull that hasn't merged, after afakt's check is back | They're free already, or belong to somebody else |
| `ReturnFailure` | Stores the failure of a [pull of an attempt](index.md#pulls-of-an-attempt) with the step or the way back, for the attempt to read | It finds the failure for that head |
| `CompareMerge` | Compares a merge with the conditions, and records what was missing | It finds its own result |
| `OpenDefect` | Writes one `Defect` for the findings that block a merged head, with their review as its origin. The item [needs the operator's yes](../../origins.md#rights-of-each-origin) only if its risk is `High`, or if the fix does more than repair what merged | It finds the `Defect` of that review |

## Signals and waits

`wake` is the only signal. The [integration](../../../project-management/integrations.md#events-from-outside) reads what happened on the forge and changes the records, so this workflow never sees an event from there.

| It waits for | Ends with | Limit |
| --- | --- | --- |
| A check | A wake after its result | 1 hour. Then the workflow has it repeated once |
| A verdict | The end of the review workflow | 1 hour, or 1 day for a person |
| A fix | The end of the build, or a new head | 1 hour until it starts, or 1 day for a person |
| Another pull | A wake after its end | None |
| The merge queue | A wake after the merge | 1 hour |
| A target branch that fails a check | A wake after it passes. The [work service](../index.md#a-failed-check-on-a-target-branch) has it repeated and repaired | 1 hour |
| A target that somebody else has | A wake when it's free | 1 hour |
| The end of a hold on a target, or the saved logs if the pull is for an incident | A wake after it | 1 day |
| The attempt, after a failure of its pull | A wake after it has closed the pull | None |
| The end of a draft | A wake after the change | 7 days |
| An answer | A wake after it | 1 day |

## Records

- **For each merge,** it writes the conditions behind it, and which of them were missing. If a late review finds something that blocks, it writes the `Defect`.
- **For a separate pull with configuration files,** it writes the targets.
- **For a pull of an attempt,** it writes the failure, if there is one, so that the attempt can read it and close the pull.
- **For every pull,** it writes its questions, the links to its builds, and each review when it opens one.

The state of the pull, its merges, and its checks come from the forge, and the integration writes those. Heads come from the integration or the [build](../build/index.md), and the pull's maker from the build.
