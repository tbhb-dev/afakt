---
type: Architecture
title: Pulls
description: The parts of a pull, and its links to work items. Covers repositories, the states of a pull, heads, and the merge queue.
x-afakt-id: 01maxde7k6f5vvjy4szptfv26f
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-28T04:20:00Z"
tags: [afakt, work-management, forge, architecture]
sidebar: {order: 2}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Pulls

A **pull** proposes to merge one branch into another in one repository. On GitHub, it's a pull request. GitHub is a forge, which means a service that hosts Git repositories. The model has only terms that fit other forges too.

## Repositories

A repository belongs to one [project](../project-management/index.md). afakt keeps the ID that the forge gave it, because the name can change.

## Parts of a pull

| Part | Meaning | Number |
| --- | --- | --- |
| Repository | Where the pull is | 1 |
| Number | What the forge calls it | 1 |
| Title and description | What changes and why | 1 |
| Target branch | Where the change goes | 1 |
| Source branch | Where the change comes from | 1 |
| [State](#states) | One of the five states | 1 |
| [Head](#heads) | The commit that it proposes | 1 at a time |
| [Work items](#work-items-of-a-pull) | What it's for | Any |

## States

| State | Meaning |
| --- | --- |
| `draft` | Not ready for a review |
| `open` | Ready for a review, or already approved |
| `queued` | In the merge queue. If a check fails there, the pull goes back to `open` |
| `merged` | The change is in the target branch |
| `closed` | Closed without a merge. Somebody can open it again |

The forge has the last word about the state. When afakt wants a merge, it asks for one and then reads what happened.

## Heads

The **head** is the commit that a pull proposes right now. Each push makes a new one. afakt keeps every head that it has seen, with the time and the launch behind it, if there was one.

An agent never pushes. After the launch has ended, afakt makes the signed commit and pushes it. Then it opens the pull. That way, afakt knows which launch a head came from, and doesn't have to believe what an agent wrote.

[Reviews and checks](reviews.md) belong to a head and not to the pull.

## Work items of a pull

A pull can have any number of [work items](work-items.md). It can also have none, as when a bot updates a dependency. afakt keeps the link. The description of the pull lists the items too, for people who read it on the forge.

The link doesn't say whether the pull finishes the item (proposed). The item's criteria show that, and a second answer on the link could contradict them.

## Open questions

1. **Does a pull from an agent always need a work item?** The proposal is yes. Each change by an agent then leads back to an intent. People and bots can open a pull without one.
2. **What about a repository that's only a folder on a computer?** It has no forge. Either afakt keeps the pulls itself there, or such a repository has none.
