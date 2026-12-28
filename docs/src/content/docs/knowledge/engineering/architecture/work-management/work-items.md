---
type: Architecture
title: Work items
description: The parts of a work item, and how afakt knows that it's done. Covers types, goals, intent, criteria, parents and children, plans, launches, progress, and who has to act.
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
| [Type](#types) | The kind of result | 1 |
| Title | What's different at the end | 1 |
| Description | The facts that somebody needs for the work | 1 |
| [Intent](#intent) | What a person wants and why | 1, or the parent's |
| [Criteria](#criteria) | Statements that show when the item is `done` | 1 or more |
| [Parent](#parents-and-children) | The bigger item that this one is part of | 0 or 1 |
| Blockers | Items that have to be `done` first. They can't form a circle | Any |
| [Plan](#plan) | How to do it | 0 or 1 |
| [Pulls](pulls.md) | The changes to code | Any, and none for a goal |
| [Launches](#launches) | The agent runs that worked on it | Any |

## Types

| Type | Result |
| --- | --- |
| `goal` | An outcome that its children deliver together |
| `feature` | Somebody can do something new (proposed) |
| `defect` | Something works again as promised (proposed) |
| `chore` | The code or the tools are in better shape, and nothing changes for users (proposed) |
| `research` | A report with the answer to a question (proposed) |

## Goals

A **goal** is a work item for a result that takes more than one piece of work. Other tools have initiatives and epics for this. afakt has one type, because the place in the tree already shows the level.

- **Its criteria are about the outcome,** such as the time that tests take. They can fail even though all its children are `done`.
- **It has no pulls.** Its children have them.
- **It can contain other goals,** to any depth.
- **An item doesn't need a goal above it.** A small fix can do without one.

Milestones and cycles aren't goals, because they group work by time and across the tree. afakt doesn't have them yet.

## Intent

The intent is what a person wants and why, in their own words, with a link to where they said it. Every work item leads back to one: its own, or the one of its nearest parent that has any. Without a parent, an item always has its own.

A reviewer needs the intent. It lets them ask whether the result is what the person wanted. The description can't answer that, because an agent may have written it.

Intent is a part of the work item, without a record of its own (proposed). Some intents take more than one piece of work. Then the item at the top has the intent, and its children are the pieces.

## Criteria

A criterion is one statement that somebody can check, such as “half of all test runs end within ten minutes.” It also says how, with one of the methods of a [verification](requirements.md#verifications).

**A work item becomes `done` when all its criteria hold.** A merged pull doesn't finish it, and neither does a launch that ended well.

**A changed criterion starts over.** Earlier evidence was about other words, so it no longer counts.

A criterion can also [refer to a requirement](requirements.md#criteria-that-refer-to-a-requirement). Its evidence is a verification, which never comes from whoever did the work.

## Parents and children

Work items form a tree, and items of any type can have children. A feature in three parts is still a feature. When an item turns out to be bigger than somebody expected, it gets children and keeps its ID, its links, and everything that has happened so far.

A parent has criteria of its own, so finished children alone don't finish it.

**An item that's over has no open work below it (proposed).** That leads to three rules:

- Before an item becomes `done` or `dropped`, somebody finishes each open child, or decides to drop or move it.
- When an item opens again, those above it open too, because their result is in doubt.
- The same happens when an item that's over gets a new child.

## Plan

A plan describes how to do one work item. It covers the code that exists already, the place for new code, the steps, and a test for each criterion. A fix inside one package doesn't need a plan. A new package, dependency, or interface does.

The plan is a record of its own with versions, because it changes separately from the item. A [review](reviews.md) counts for one version only.

## Launches

An [agent launch](../../../terms/agent-launch.md) works on one work item or on none. It has one kind of work, such as a plan, a build, or a review. afakt records what came out of it, such as a version of the plan or a head of a pull. An [agent session](../../../terms/agent-session.md) doesn't belong to an item, because one conversation can be about any number of them.

## Progress

A work item doesn't repeat what its pulls already say. Suppose that it has one in review, while another is still a draft and two have merged. Is the item in review? For three of its pulls, that would be wrong.

afakt works out the progress from the plan, the launches, and the pulls instead. The item stores only what isn't recorded anywhere else (proposed):

| State | Meaning |
| --- | --- |
| `draft` | Somebody is still writing it |
| `ready` | Somebody else has [approved](reviews.md#reviews) this version, and work can start |
| `done` | All criteria hold. Goals also need a [validation](requirements.md#validations) |
| `dropped` | Nobody is going to do it. The item says why, and names the one that replaces it, if there is one |

An item that's `done` or `dropped` can open again, with a reason. If somebody changes the intent, the description, or the criteria of a `ready` one, it goes back to `draft`.

**Paused isn't a state.** Somebody can pause an open item and say why. afakt then starts nothing new for it, or for any item below it (proposed).

## Who has to act

For each open work item and each open pull, afakt answers one question: who or what does it wait for, why, and since when? Sometimes that's a person who has to decide something, or a reviewer. It can also be a running check or another work item. If it's nobody, the next step can start.

The server works this out in one place, and screens, commands, and notifications all show its answer. Each kind of wait has a limit. After that, afakt tells somebody, because work that waits is easy to forget (proposed).

## Open questions

1. **How does a person say what comes first?** Work items don't have a priority yet. One way is a value on each item, and another is one order for the whole project.
2. **Are these the right types?** The trial covers only `goal`, and the others are proposals.
3. **Can a goal have a plan?** The proposal is yes. Its plan describes the children and their order.
4. **What's the short name of an item?** People need something to say and type. `AF-12` would have a prefix from the project and a number.
5. **How do work items and work keys fit together?** A [work key](../../../terms/work-key.md) keeps two launches from doing the same work at once. The proposal is the item and the kind of work, so that a review can run while a build does.
