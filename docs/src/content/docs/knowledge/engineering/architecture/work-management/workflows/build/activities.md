---
type: Architecture
title: Activities and waits of the build workflow
description: What the build workflow calls, what it waits for, and which records it writes.
x-afakt-id: 01mb12wmj7f1d9vw8xf7gz5yys
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T03:49:00Z"
tags: [afakt, work-management, workflows, architecture]
sidebar: {label: Activities and waits, order: 8}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Activities and waits of the build workflow

This page lists what the [build workflow](index.md) calls, what it waits for, and which records it writes.

## Activities

| Activity | What it does | If it runs twice |
| --- | --- | --- |
| `MayStart` | Says whether [the launch can begin](../common-rules.md#before-each-launch) | It only reads |
| `FixInputs` | Reads the newest commit of the branch, and the versions of the item, the plan, and the findings. Without an item, it reads the request | The first answer stays in the workflow's history |
| `CreateAgent`, `Wait`, `Send` | The [calls for the maker](../agents.md#agents-and-their-launches) | They find the agent or the launch of that step |
| `RecordAgent` | Writes the maker's ID to the build's record, and to the item or the pull if there is one. It also writes the [link between the launch and its subject](../../agents.md#parts-of-the-link) | It finds the ID and the link |
| `CheckResult` | Checks the maker's [`results.json`](../../../workloads/input-output.md#output) against the build's schema | It only reads |
| `Push` | Moves the source branch to the maker's commit, if the branch is where the build expects it, from a [one-off workload](../../../workloads/snapshots.md#the-build-workflow) | The branch is there already |
| `OpenPull` | Opens the pull, and switches on [merging by the forge](../pull/merges.md#merges-by-the-forge) | It finds the open pull of that source branch |
| `StoreText` | Writes the answers of a `fix` to their findings, or a short report as a comment on the item. Without an item, the report goes into the build's record | It finds the text of that launch |
| `StoreHead` | Records the head, the pull with its maker, and the pull's links to the build and to its work items | It finds the head |

Nobody has named an activity for the snapshot yet, or for the workload that runs the checks and hooks. Both are open.

**The link exists while the agent works,** and not only afterward. Otherwise, the item or the build would look as if nobody had started. `CreateAgent` returns the agent's ID at once, and `RecordAgent` runs before `Wait`. With that ID, everybody can read the launch's ID too. `Send` returns only at the end of the launch, so `RecordAgent` runs beside it. The record has the agent's ID already. With that ID, `RecordAgent` looks for the agent's open launch, and tries again until there is one. It's the right one, because an agent has at most one, and `MayStart` found none before. What if the launch is over before `RecordAgent` finds it? Then the result of `Send` has the launch's ID.

## Signals and waits

A build doesn't listen to `wake`. It keeps the inputs that it started with, so a change to the item can't confuse it. The one thing that it reacts to is a cancellation.

| It waits for | Limit |
| --- | --- |
| A place for the workload | [1 hour](../../waiting.md#kinds-of-wait). Then afakt tells somebody, and the build goes on waiting |
| The agent | The launch's own time limit, which counts only [after a worker has claimed the workload](../../../agents/workflows/agent-dispatcher/activities.md#activities) |
| The forge, for example during the push | [10 minutes for all tries](../common-rules.md#time-limits). Then it goes on when the forge answers again |

## Records

It writes the head, the pull, and the pull's links to the build and the work items. The result of the build, the maker's ID, the answers to findings, the comment with a short report, and the links to the launches come from here too. It never writes a verdict, a check, or a merge, and it doesn't change the item or its plan.
