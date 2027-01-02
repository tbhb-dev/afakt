---
type: Architecture
title: Activities and waits of the publication workflow
description: What the publication workflow calls, what it waits for, and which records it writes.
x-afakt-id: 01mb12wmqnf5xajv5qer6wge74
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T08:21:49Z"
tags: [afakt, release-management, workflows, architecture]
sidebar: {label: Activities and waits, order: 8}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Activities and waits of the publication workflow

This page lists what the [publication workflow](index.md) calls, what it waits for, and which records it writes.

## Activities

| Activity | What it does | If it runs twice |
| --- | --- | --- |
| `ReadPublication` | Reads the publication with its release, attempts, blockers, and the other publications at this destination | It only reads |
| `LookAtDestination`, `ReadDestination` | Read what the destination has: versions, digests, channels, and marks. The second one compares that with the goal of the attempt | They only read |
| `StartAttempt` | Checks the conditions for [a release](conditions.md#conditions-for-the-start) or [a withdrawal](conditions.md#conditions-for-a-withdrawal), and writes the attempt | It finds the attempt that's `running` |
| `MayWrite` | Says whether the [next write](conditions.md#before-each-write) may begin | It only reads |
| `SendArtifacts` | Sends the artifacts that are missing | It looks first, and finds them |
| `MoveChannel` | Points a channel to this release, or after a withdrawal to an earlier one | It points there already |
| `MarkVersion`, `RemoveMark`, `TakeBack` | Mark a version as bad, take that mark off after an undone withdrawal, or take the version back from a review | It has the mark, has none any more, or isn't in review any more |
| `StoreArrival` | Stores that people can get the release here, and in which channels. Sets the release to `released` if it's still `open` | It finds the arrival and the channels |
| `EndAttempt` | Stores the state of the attempt with its cause, and the state and the channels of the publication | The attempt has ended already |
| `EndPublication` | Ends the publication without another attempt, as `skipped`, `published`, or `withdrawn`, with the reason | It has ended already |
| `Ask`, `OpenItem` | Write a question or a work item, with this publication as the subject | They find the one of that attempt |

After `StoreArrival`, `EndAttempt`, and `EndPublication`, everything that waited gets a wake, such as a publication with this one as its blocker, or a work item with a criterion about the release.

**An error is never “nothing there”.** If a look fails, the workflow doesn't know what the destination has, and nothing begins.

## Signals and waits

`wake` comes after a change to the release, a verdict or an answer, a withdrawal, the end of another attempt, or a message from the destination that the integration has read.

| It waits for | Ends with | Limit |
| --- | --- | --- |
| A verdict, a yes, or another condition | A wake after it | None here. The [release workflow](../release/activities.md#signals-and-waits) has the limit |
| A blocker | A wake after its end | None, because it has limits of its own |
| Its turn at the destination | A wake after the end of the other attempt | 1 hour, and then afakt tells somebody |
| A destination that's down | Another attempt | 1 day, or 15 minutes for a withdrawal, and then afakt tells the operator |
| The result of a write | Another look, every minute | 15 minutes, or 1 day for a store. Then the attempt has `failed` |
| The review by a store | A wake, or a look every hour | 7 days, and then afakt tells the operator |
| A work item after a refusal | A wake after its end | None, because it has limits of its own |
| An answer | A wake after it | 1 day |
| The later version that marks this one as bad | A wake after its publication | 15 minutes, and then afakt tells the operator |

The numbers are first guesses, except for the 15 minutes of a withdrawal and the day for a destination that's down. Those come from [the model](../../publishing.md#withdrawals).

Between two attempts, the workflow sometimes starts over with an empty history. The release workflow still gets its result.

## Records

It writes each attempt with its state and cause, the state and the channels of the publication, and the time when people could first get the release. It also writes its questions and work items. Of the release, it only ever sets the state `released`. It never changes the notes, the artifacts, or another publication.
