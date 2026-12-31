---
type: Architecture
title: Activities and waits of the release workflow
description: What the release workflow calls, what it waits for, and which records it writes.
x-afakt-id: 01mb12wmq5eqva4yh06nheqy60
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T08:21:49Z"
tags: [afakt, release-management, workflows, architecture]
sidebar: {label: Activities and waits, order: 8}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Activities and waits of the release workflow

This page lists what the [release workflow](index.md) calls, what it waits for, and which records it writes.

## Activities

| Activity | What it does | If it runs twice |
| --- | --- | --- |
| `ReadRelease` | Reads the release with its product's settings, artifacts, notes, verdicts, answers, publications, pauses, and the newer releases of its line, all in one transaction | It only reads |
| `CheckCommits` | Says which of the first three [conditions](build-and-notes.md#proof-for-the-commits) don't hold, and whether a repair has merged | It only reads |
| `StartBuild` | Asks the build system for a build, with the ID of the release and the number of the try as its key | It finds the build with that key |
| `CancelBuild` | Stops a build | It's over already |
| `StoreArtifacts` | Checks the evidence, and stores each artifact with its digest | It finds the same digests |
| `WriteNotes` | Writes the notes from the titles of the pulls | It finds the version that it wrote |
| `CheckNotes` | Checks a draft. Then it stores a version of the notes, or an answer to each finding | It finds the records of that launch |
| `MayStart`, `OpenReview`, `Ask` | The same as [for a work item](../../../work-management/workflows/work-item/activities.md#activities) | |
| `CreateAgent`, `Wait`, `Send` | The [calls for an agent](../common-rules.md#agents) | They find the agent or the launch of that step |
| `RecordAgent` | Writes the ID of the agent for `notes` to the release, and the link to the launch | It finds the ID and the link |
| `OpenPublication` | Writes the publication of one destination as `waiting`, before its workflow starts | It finds the publication |
| `DropRelease` | Sets `dropped` with the reason, if [no destination can have the release](channels.md#drop-or-withdraw). In the same transaction, it writes the `Defect` and opens the next release, if the move and the [start of the product](../index.md#who-opens-a-release) call for that | The release is `dropped` already |
| `OpenDefects` | Writes the items after a [withdrawal](channels.md#a-withdrawal) | It finds the item for each product |
| `WarnUsers` | Adds the reason of the withdrawal to the notes, while the release is `withdrawn` | It's there already |

## Signals and waits

`wake` is the only signal. The result of a child or an agent comes straight from it. The limits come from [What work waits for](../../../work-management/waiting.md#kinds-of-wait).

| It waits for | Ends with | Limit |
| --- | --- | --- |
| A check of a commit | A wake after its result | 1 hour |
| A repair | A wake after its merge, and another once its `Defect` is `Done` or waits only for a release or an environment | None, because its `Defect` has limits of its own |
| The build | A wake from the integration | 1 hour |
| The agent for `notes` | The launch's result | The launch's own time limit |
| A verdict on the release | The end of the review workflow | 1 hour, or 1 day for a person |
| A yes, or another answer | A wake after it | 1 day |
| Time in a channel | Its timer | The condition's own time |
| A check in an environment | A wake after it | 1 day |
| A publication | The end of its workflow | None. It has limits of its own |

After a limit, afakt tells somebody, and the wait goes on. No limit lets a release into a channel.

## Records

| Writes | Never writes |
| --- | --- |
| The artifacts and evidence, from the build | The version, the commits, and the state `withdrawn`, which come from the work service |
| The notes, whoever wrote them | A verdict or an answer |
| Reviews, questions, and publications, when it opens them | The state of a publication, or an attempt |
| The state `dropped`, and the items after a failed build or a withdrawal | The state `released`, which comes from the [publication workflow](../publication/index.md) |
| The agent for `notes`, and the links to its launches | A change, or a deployment |
