---
type: Architecture
title: Plans in the work item workflow
description: Which work items don't need a plan, and how the workflow keeps track of the pulls and changes in one.
x-afakt-id: 01mb12wmhbe3sv2a3vxtrxyhgj
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T03:49:00Z"
tags: [afakt, work-management, workflows, architecture]
sidebar: {label: Plans, order: 1}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Plans in the work item workflow

This page says when the [work item workflow](index.md) needs a plan, and what it does with the pulls and changes in one.

## Items without a plan

A small fix [doesn't need a plan](../../work-items.md#plan), but the model doesn't say who decides that. The proposal is a field on the item, “needs a plan”, which its author sets. The reviewer can disagree with it in a finding. A program sets it to yes if the item's product has two or more repositories, because the item alone doesn't say which one to change. It leaves out an item whose result is [a person's action](verification.md#a-persons-action). Every item with a [change](#changes-of-a-plan) needs a plan as well (proposed), because the workflow writes only the changes of an approved one.

## Pulls of a plan

A plan leads to pulls, to [changes](#changes-of-a-plan), or to both. If the item is too big for that, the plan lists children instead, and says which criteria each of them serves. For each pull, it says (proposed):

- the repository and the target branch,
- what it delivers, and which of the plan's other pulls have to merge first,
- an estimate of its size in changed lines, and what the change gains.

The workflow starts every build whose earlier pulls have merged, so work in two repositories can overlap. On one target branch, each build waits for the one before.

**A program compares the estimate with the result.** If a build passes twice the estimate, it doesn't get a pull. The plan was wrong about the cost, and a reviewer has to judge again whether the gain justifies it.

**People can read the approved plan where they read the pull.** The description of each pull has a link to that version of the plan in afakt. On the forge, it also has the plan's list of pulls with their order.

## Changes of a plan

A plan can also contain [changes](../../../change-management/changes.md), next to its pulls or without any (proposed). A database that needs a bigger disk takes one change and no pull. For each change, the plan says:

- what's different at the end, and why,
- its targets,
- which of the plan's pulls and other changes have to be over first.

`OpenChanges` writes a change once the earlier parts of the plan are over. The [change workflow](../../../change-management/workflows/change/index.md) does the rest. In the same way, a pull can wait for a change, and its build then starts only after that one is `done`.

- **The approval of the plan doesn't permit the steps.** They need [a permission of their own](../../../change-management/workflows/change/permission.md#who-has-to-decide).
- **Each pull and each change in a plan has an ID,** and keeps it in later versions (proposed). A new version then doesn't repeat what has merged or is `done` already.
