---
type: Architecture
title: Reviews and checks
description: How afakt records judgments and test results. Covers what a review can judge, who may review, checks, and when a result is out of date.
x-afakt-id: 01maxde7ycehdbxcq2a1cc06rp
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-28T04:20:00Z"
tags: [afakt, work-management, reviews, architecture]
sidebar: {order: 3}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Reviews and checks

A **review** is the judgment of one reviewer. Programs give results too, such as a test in CI, and one of those is a **check**. Both belong to one version of what they looked at. When that changes, they remain in the history but no longer count.

This page is a proposal, except for the [settled points](index.md#settled-points).

## Reviews

| Subject | Question for the reviewer | Version |
| --- | --- | --- |
| [Work item](work-items.md) | Would this fulfill the [intent](work-items.md#intent)? | The version of its text |
| [Plan](work-items.md#plan) | Does it reach the criteria, and is there a simpler way? | The versions of the plan and the item |
| [Pull](pulls.md) | Does the change do what the work item and the plan say? | The [head](pulls.md#heads), and the versions of the items and the plan |

**A changed work item needs new reviews.** Somebody approved the plan and the code for the old criteria. After a change there, both wait for a review again, even without a new commit.

Each review has a verdict, `approved` or `changes-requested`, and its findings. It also records the reviewer, and the launch if the reviewer was an agent.

Agents and people write reviews in afakt, and an [integration](../project-management/integrations.md#events-from-outside) brings in those from a forge. They're all the same kind of record, so whatever waits for a review doesn't need to know where it came from. A review on the forge without a verdict becomes a [comment](index.md#parts-of-every-record).

**A review counts only if the reviewer may judge work in this project.** On a public repository, anybody can write one. For an approval from a forge, afakt also has to know which versions of the work items and the plan the reviewer saw.

**A reviewer never judges their own work.** For an agent, both the launch and the session have to be different from the ones behind that version. The forge can't enforce this, because it only compares accounts, and all agents can share one. afakt checks it from its own records.

## Checks

A check has a name, a state, and the commit that it ran on. It's `running`, `passed`, `failed`, or `skipped`. The commit is the head of a pull, or the one that the queue tested for a [merge](pulls.md#merges).

A review can't overrule a failed check. Each merge keeps the reviews and checks that allowed it, so that anybody can see later why the code got in.

## Open questions

1. **How often does a version need an approval?** The proposal is once, with a setting for projects that want more. A reviewer who asked for changes has to approve too.
2. **Does a new head always need a new review?** The proposal is yes. A head that only merges the target branch could be an exception, if afakt can show that the pull's own change is still the same.
3. **Which checks does a merge need?** The proposal is to follow the forge's own rules for the target branch.
4. **How does afakt know what a reviewer on a forge saw?** The proposal is to take the versions that the forge showed when they wrote the review.
