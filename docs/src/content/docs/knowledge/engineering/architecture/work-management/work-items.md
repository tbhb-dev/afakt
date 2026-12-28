---
type: Architecture
title: Work items
description: The parts of a work item, and how afakt knows that it's done. Covers intent, criteria, parents and children, plans, launches, progress, and who has to act.
x-afakt-id: 01maxde6r0fgctecsnn8pp55pr
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-28T04:20:00Z"
tags: [afakt, work-management, architecture]
sidebar: {order: 1}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Work items

A **work item** is something that somebody wants done. It belongs to one [project](../project-management/index.md). It doesn't belong to a repository, because an item can need changes in two of them or in none.

## Parts of a work item

| Part | Meaning | Number |
| --- | --- | --- |
| Title | What's different at the end | 1 |
| Description | The facts that somebody needs for the work | 1 |
| [Intent](#intent) | What a person wants and why | 1, or the parent's |
| [Criteria](#criteria) | Statements that show when the item is `done` | 1 or more |
| [Parent](#parents-and-children) | The bigger item that this one is part of | 0 or 1 |
| Blockers | Items that have to come first | Any |
| [Plan](#plan) | How to do it | 0 or 1 |
| [Pulls](pulls.md) | The changes to code | Any |
| [Launches](#launches) | The agent runs that worked on it | Any |

## Intent

The intent is what a person wants and why, in their own words, with a link to where they said it. Every work item leads back to one: its own, or the one of its nearest parent that has any. Without a parent, an item always has its own.

A reviewer needs the intent. It lets them ask whether the result is what the person wanted. The description can't answer that, because an agent may have written it.

Intent is a part of the work item, without a record of its own (proposed). Some intents take more than one piece of work. Then the item at the top has the intent, and its children are the pieces.

## Criteria

A criterion is one statement that somebody can check, such as “half of all test runs end within ten minutes.” **A work item becomes `done` when all its criteria hold.** A merged pull doesn't finish it, and neither does a launch that ended well.

Each criterion keeps its evidence, with the commit or the measurement, the time, and the person or agent who checked it. That's never whoever did the work.

## Parents and children

Work items form a tree. A parent has criteria of its own, so finished children alone don't finish it. That matters when each part works and the result still misses the goal.

The levels have no types of their own, such as epic or initiative (proposed). Other tools call an item with children an epic.

## Plan

A plan describes how to do one work item. It covers the code that exists already, the place for new code, the steps, and a test for each criterion. A fix inside one package doesn't need a plan. A new package, dependency, or interface does.

The plan is a record of its own with versions, because it changes separately from the item. A [review](reviews.md) counts for one version only.

## Launches

An [agent launch](../../../terms/agent-launch.md) works on one work item or on none. afakt records what came out of it, such as a version of the plan or a head of a pull. An [agent session](../../../terms/agent-session.md) doesn't belong to an item, because one conversation can be about any number of them.

## Progress

A work item doesn't repeat what its pulls already say. Suppose that it has one in review, while another is still a draft and two have merged. Is the item in review? For three of its pulls, that would be wrong.

afakt works out the progress from the plan, the launches, and the pulls instead. The item stores only what isn't recorded anywhere else (proposed):

| State | Meaning |
| --- | --- |
| `draft` | Somebody is still writing it |
| `ready` | Work on it can start |
| `done` | All criteria hold |
| `dropped` | Nobody is going to do it, and the item says why |

## Who has to act

For each open work item and each open pull, afakt answers one question: who or what does it wait for, why, and since when? Sometimes that's a person who has to decide something, or a reviewer. It can also be a running check or another work item. If it's nobody, the next step can start.

The server works this out in one place, and screens, commands, and notifications all show its answer.

## Open questions

1. **Which types does afakt have?** The proposal is `feature`, `defect`, `chore`, and `research`, one for each kind of result. A research item ends with a report and has no pull.
2. **What's the short name of an item?** People need something to say and type. `AF-12` would have a prefix from the project and a number.
3. **How do work items and work keys fit together?** A [work key](../../../terms/work-key.md) keeps two launches from doing the same work at once. The ID of the item isn't enough as the key if a review may run while a build does.
