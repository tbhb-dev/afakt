---
type: Architecture
title: Pulls
description: The parts of a pull and its links to work items. Covers repositories, states, heads, merges, and the merge queue.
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

This page is a proposal, except for the [settled points](index.md#settled-points).

## Repositories

A repository belongs to one [project](../project-management/index.md). It comes from one [integration](../project-management/integrations.md), so a project can have repositories in two or more forges. afakt keeps the ID that the forge gave it, because the name can change. On GitHub, that's the numeric `repository.id`. Across all projects, afakt takes each pair of a forge's address and such an ID only once. This also holds when two providers have that address.

Branches have records too, with an ID of their own. The record has the name and the newest commit. A new commit there can start other work, such as the preparation of a [prebuilt workspace](../workspaces/volume.md#prebuilt-workspaces-later).

## Parts of a pull

| Part | Meaning | Number |
| --- | --- | --- |
| Repository | Where the pull is | 1 |
| Number | What the forge calls it | 1 |
| Title and description | What changes and why | 1 |
| Target branch | Where the change goes, as a link to the branch's record | 1 |
| Source branch | Where the change comes from: its name, with the name of its repository and the forge's ID for that. It can be in a fork, which has no record in afakt | 1 |
| [State](#states) | One of the four states | 1 |
| [Head](#heads) | The commit that it proposes | 1 at a time |
| [Merges](#merges) | The attempts to merge it | Any. At most one succeeds |
| Blockers | Pulls that have to merge first, also in other repositories. [Nothing can wait for itself](work-items.md#blockers) | Any |
| [Work items](#work-items-of-a-pull) | What it's for | Any |
| [Builds](workflows/build/index.md#the-record-of-a-build) | The one that opened it, with who asked for it, and one for each `Fix`. A pull from outside afakt has only those for a `Fix` | Any |

## States

| State | Meaning |
| --- | --- |
| `Draft` | Not ready for a review |
| `Open` | Ready for a review, or already approved |
| `Merged` | One of its merges succeeded |
| `Closed` | Closed without a merge. Somebody can open it again |

The forge has the last word about the state. A pull in the merge queue is still `Open`, and its merge is `Queued`.

## Heads

The **head** is the commit that a pull proposes right now. Each push moves the pull to another one, which also ends a queued merge. afakt keeps every head that it has seen, with the time and the [launch](agents.md) behind it, if there was one. There's one record for each pull and commit (proposed). After a push back to an earlier commit, the pull refers to the old record again. Its history says when.

An agent never pushes. It commits, and the [build workflow](workflows/build/index.md) pushes that signed commit from a workload of its own, in [these stages](../workloads/snapshots.md#the-build-workflow). Then it opens the pull. That way, afakt knows which launch a head came from, and doesn't have to believe what an agent wrote.

[Verdicts](reviews.md#verdicts) belong to a head and not to the pull, and [checks](reviews.md#checks) to its commit.

**A blocker can close without a merge.** Then the pull no longer waits for it, and needs a new review. The earlier verdicts expected both changes, so the new one has to say whether this one also works alone. That can be a review of the same head.

**A conflict with the target branch belongs to a head too.** It can appear without a push, when that branch moves. The pull then [waits for a fix](waiting.md#kinds-of-wait).

## Merges

A **merge** is one attempt to bring one head of a pull into the target branch. When a test fails in the merge queue, the pull falls out, and somebody can put it in again. Each time is a merge of its own, so the reason for every failure remains.

| Part | Meaning |
| --- | --- |
| Head | The commit that it merges |
| Reason | The verdicts and checks that allowed it, or what was missing when somebody merged on the forge anyway |
| Requester | Who asked for it. That can also be somebody on the forge |
| State | `Queued`, `Merged`, `Failed`, or `Withdrawn`. A failure has its cause, or a note that the forge no longer has it. Somebody withdraws a merge by taking the pull out of the queue, and a [pause](waiting.md#pauses) does that too |
| Tested commit | The commit that the queue made and tested, with its own checks |
| Result | The new commit on the target branch, after a success |

The queue can test two or more pulls together. Their merges then have the same tested commit, so afakt doesn't need a record for the group. If it fails, they all fail. Without a queue, a merge goes straight to `Merged` or `Failed`.

The forge does the merging. afakt asks for it, and then reads what happened. The request contains the head that the verdicts are about. If somebody has pushed another one since then, GitHub [refuses it](https://docs.github.com/en/rest/pulls/pulls#merge-a-pull-request). A merge that somebody starts on the forge gets a record too.

**afakt can't undo a merge.** On GitHub, administrators can [merge without an approval](../../../../../../constraints/github-merge-without-approval.yaml). Suppose that somebody does that although a verdict asked for changes. Then the pull is `Merged` with a record of what was missing, and afakt tells the operator. A finding that blocks becomes a `Defect`, and a head without a verdict [still gets its review](workflows/pull/index.md#moves). That doesn't hold up its work items, which only have to meet [their conditions](work-items.md#conditions-for-done).

## Work items of a pull

A pull can have any number of [work items](work-items.md). It can also have none, as when a bot updates a dependency. Another example is a [build without a work item](workflows/build/index.md#a-build-without-a-work-item), whose record says who asked, and for what. afakt keeps the link. The description of the pull lists the items too, for people who read it on the forge.

**Text on the forge doesn't make a link by itself** (proposed). afakt links the pulls that it opens. In a person's pull, an `Issue:` trailer can do it, but only if its author has access and the issue is an item of the same project.

Whether the pull finishes the item isn't on the link. The item's criteria show that, and a second answer could contradict them.

## Open questions

1. **What do screens call a pull?** The proposal is “Pull” everywhere in afakt, and “pull request” only on the link to GitHub.
2. **What about a repository that's only a folder on a computer?** It has no forge. Either afakt keeps the pulls itself there, or such a repository has none. The proposal is that it can later be an integration of its own kind.
