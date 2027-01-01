---
type: Architecture
title: The maker in the build workflow
description: Which agent makes the code of a build, what it gets, and which checks come before the push.
x-afakt-id: 01mb12wmj3feqrw69cngsp8tkj
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T03:49:00Z"
tags: [afakt, work-management, workflows, architecture]
sidebar: {label: The maker, order: 1}
x-afakt-relations:
  describes:
    - ../../../../../../../../requirements/server/work-service/build-failed-hook.yaml
    - ../../../../../../../../requirements/server/work-service/build-secret-in-any-commit.yaml
    - ../../../../../../../../requirements/server/work-service/build-stale-workspace.yaml
    - ../../../../../../../../requirements/server/work-service/build-too-big.yaml
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# The maker in the build workflow

This page says who makes the code in the [build workflow](index.md), and which checks come before the push.

## The maker

The agent that makes the code is the maker. It's [a conversation](../../../workloads/snapshots.md#the-build-workflow), and it stays from the first build to the last fix:

| Situation | What the build calls |
| --- | --- |
| The item has no maker for this target branch, or the pull has none, such as one that a person hands over | `CreateAgent` and `Wait` |
| A person asked for the build [without a work item](index.md#a-build-without-a-work-item) | `CreateAgent` and `Wait`. Each later `Fix` of its pull goes to this maker |
| The maker is there, as for most fixes and for each repair after a failed output, check, or hook | `Send`, which [goes on with the conversation](../agents.md#what-carries-over) |
| One of the [four cases](../agents.md#who-gets-the-work) for a new maker is true, for example a changed plan | `CreateAgent` and `Wait`. The new maker takes the place of the earlier one in the record |

- **The record has the maker's ID from the start.** As soon as `CreateAgent` returns, `RecordAgent` writes the agent's ID to the build's record. It also goes to the item, or to the pull for a `Fix`. When the build opens a pull, that gets the ID too. Each `Fix` finds the maker there. Another build of the item takes the maker of its last pull on that branch, because a `Fix` may have created a new one.
- **One agent can do every kind.** `Build` and `Fix` have [the same rights](../../agents.md#rights-of-each-kind). The fix of a report needs no more than `Research` has.
- **Its workspace has to be at the start commit.** The maker still has its files from last time, but the branch may have moved, for example because the pull workflow merged the target branch. afakt fills a workspace [only once](../../../workspaces/volume.md#the-first-instance-only), and the design doesn't say yet how the new commit gets there. Without it, the maker's commit could take back somebody else's change.

## Inputs for the agent

- **The current item and the approved plan,** each in the version that the review was about. Without an item, it gets the [request](index.md#the-record-of-a-build), word for word. A `Fix` of such a pull gets that request too, so the provider of its agent also sees it.
- **For a `Fix`, everything that's wrong at once.** That includes the findings, each failed check, and the cause of a failed merge, so that one fix can settle them together.
- **Each question with its answer,** in the person's own words.
- **After a lost launch, the order to look first** at [what's already there](../agents.md#after-a-failed-launch).
- **The command that runs the repository's checks.** The agent runs it before it ends, so that CI has nothing new to say. Its word for that isn't proof. The [checks](../../reviews.md#checks) on the head are.
- **What to leave:** its commits. Also, in [`results.json`](../../../workloads/input-output.md#output), the ID of the last one, the results of its tests, and the pull's title and description.
- **The limit for the size, and what to do there:** leave out a part that works without the rest, and say so.

It gets [signing](../../../workloads/snapshots.md#the-build-workflow) for its commits, and no credential for a push.

## Before the push

The workflow's [checks and hooks](../../../workloads/snapshots.md#the-build-workflow) run on the maker's commits before the push, because so far they're only the agent's claim. Here's what they mean for a build:

- **Restricted paths** are the files that this kind of work [may not change](../../origins.md#risk-of-an-improvement).
- **The title, the description, and each commit message** have the form that the project's settings require.
- **The size of the patch** is at most twice the estimate. Without a plan, the project's limit for one pull takes the place of the estimate. If the operator has allowed more in an answer, that number counts.

A failed check goes back to the maker as its next message. For a secret, the operator also gets a message. It has the name of the file and the kind of secret, never the secret itself. For the size, the maker gets one more try. If the change is still over the limit after that, the build ends as `TooBig` (proposed).

A short report only has to pass the check for secrets, because nothing pushes it. A report with a secret never leaves the server. The build ends as `Failed`, and the operator gets the same message.
