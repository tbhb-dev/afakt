---
type: Architecture
title: Publication workflow
description: How afakt brings one release to one destination, or out of it again, with the states and moves of the workflow.
x-afakt-id: 01mb0e8bxwfap90d1c2gqpk8hn
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T08:21:49Z"
tags: [afakt, release-management, workflows, architecture]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Publication workflow

One run of this workflow makes one destination agree with one release. It compares the two, and makes [attempts](../../publishing.md#attempts) until the destination has what the release says. After a withdrawal, that means taking the release out of each channel there. Everything here is a proposal.

| | |
| --- | --- |
| Started by | The [release workflow](../release/index.md), as a child, after `OpenPublication` has written the record |
| ID | `publication/PUBLICATION`, with the ID of the publication's record |
| Ends | With the publication `published`, `skipped`, or `withdrawn`. For another channel or a withdrawal, the release workflow starts a new run |
| Starts | Nothing. It writes a question or a work item if it can't go on |

It's the only part of afakt that writes to a destination. No agent takes part in it.

These pages have the rest:

- [Conditions](conditions.md)
- [Attempts and withdrawals](attempts.md)
- [Activities and waits](activities.md)
- [Faults](faults.md)

## States

![A publication starts in ready. Once all conditions hold, sending follows, and after each write comes confirming. If the artifacts are there but another write is missing, such as the one for the channel, confirming leads back to sending. When the destination shows everything, the publication is published, or withdrawn after a withdrawal. After a failure that can pass, the publication is ready again. If a look then finds that an earlier write has arrived after all, ready leads straight to published or withdrawn. If the destination says no, sending and confirming lead to refused. From there, the publication goes back to ready if its work item is Done without a pull, or ends as skipped. Another digest leads from ready or confirming to asking, and the operator's answer to ready or skipped. From ready, the publication is skipped if a newer release takes its place. A run that finds an attempt from before starts in confirming.](./states.d2)

| State | What happens |
| --- | --- |
| `ready` | The workflow looks at the destination, and waits for the conditions of [a release](conditions.md#conditions-for-the-start) or [a withdrawal](conditions.md#conditions-for-a-withdrawal) |
| `sending` | A program does one [write](attempts.md#the-writes-of-an-attempt), such as sending the artifacts |
| `confirming` | A program reads the destination, or a store has the release in review |
| `refused` | The destination has said no, and a [work item](attempts.md#after-a-refusal) is open for it |
| `asking` | The operator has a question, for example because [other files are there](attempts.md#other-files-at-the-destination) |

The record says `waiting` during all five, or `published` if the release is there already and has to get out or into another channel. After an [undone withdrawal](../release/channels.md#an-undone-withdrawal), it says `withdrawn` until the release is back. The newest attempt is `running` in `sending` and `confirming`.

The diagram leaves out how a [withdrawal](attempts.md#withdrawals) interrupts `refused` and `asking`, and what follows if the destination refuses one. It also leaves out that a publication ends as `published`, and not as `skipped`, if people can already get the release there, or as `withdrawn` if it still has the mark of an undone withdrawal. The table has each of these ends.

## Moves

| From | When | To | What the workflow does |
| --- | --- | --- | --- |
| Start | The destination lacks something that the release says | `ready` | Runs `LookAtDestination` |
| Start | An attempt is `running` | `confirming` | Reads the destination, because nobody knows how far that attempt got |
| `ready` | People can already get the release here, but something is still missing | `ready` | Runs `StoreArrival` at once, also during a pause, and waits for the conditions |
| `ready` | Nothing is missing any more, because the write of a [failed attempt](attempts.md#after-a-failed-attempt) has arrived after all, or a later version has marked this one as bad | `published`, or `withdrawn` after a withdrawal | Runs `StoreArrival` if people can get the release, and then `EndPublication`. The failed attempt stays `failed`. That takes no other attempt and no permission |
| `ready` | Something is missing, and all conditions hold for [a release](conditions.md#conditions-for-the-start) or [a withdrawal](conditions.md#conditions-for-a-withdrawal) | `sending` | Runs `StartAttempt`, and then the first write that's missing |
| `ready` | The version is there with [another digest](attempts.md#other-files-at-the-destination), and nobody has withdrawn the release | `asking` | Asks the operator, and doesn't send anything |
| `ready` | Nothing can bring it here any more. Each missing channel [no longer takes it](../index.md#settled-releases), or a blocker is `skipped`, or the release is `dropped` | `skipped`, or `published` if people can already get it here. `withdrawn` if it still has the [mark](attempts.md#the-writes-of-an-attempt) of an undone withdrawal | Runs `EndPublication` with the reason |
| `ready` | Somebody has withdrawn the release, and the look doesn't find it here, not even in a store's review | `skipped` | Runs `EndPublication` with the reason |
| `sending` | The write is over, or its answer never arrived | `confirming` | Reads the destination |
| `sending` | [`MayWrite`](conditions.md#before-each-write) says no, or the destination doesn't answer at all | `ready` | Ends the attempt as `failed`, with the cause |
| `sending`, `confirming` | The destination refuses the release | `refused` | Ends the attempt as `failed`, and [writes a work item](attempts.md#after-a-refusal) |
| `sending`, `confirming` | The destination refuses a withdrawal | `asking` | Ends the attempt as `failed`, and asks the operator |
| `confirming` | The artifacts are there, but the channel, a store's offer, or the [removal of a mark](attempts.md#the-writes-of-an-attempt) is missing | `sending` | Runs `StoreArrival` if people can already get the release. Then it does the next write |
| `confirming` | Within the limit, the destination shows everything that the release says, even if that took only one write | `published` | Runs `StoreArrival`, and then `EndAttempt` with `succeeded` |
| `confirming` | After a withdrawal, no channel here offers the release any more, and it has its mark if the destination knows marks | `withdrawn` | Runs `EndAttempt` with `succeeded` |
| `confirming` | It doesn't show it within the limit | `ready` | Ends the attempt as `failed` |
| `confirming` | It shows another digest | `asking` | Ends the attempt as `failed`, and asks the operator |
| `confirming` | Somebody withdraws the release while a store has it in review | `ready` | Ends the attempt as `failed`, with the withdrawal as the cause. The attempt of the withdrawal takes it back from the store |
| `refused` | The item is `Done` without a pull, and no newer release has taken this one's place | `ready` | Looks again |
| `refused` | The item is `Done` with a pull | `refused` | Waits for the release with that pull, because these artifacts would only get the same answer |
| `refused` | The item is `Dropped`, or a newer release has taken this one's place | `skipped`, `published`, or `withdrawn`, as in the row for `ready` | Runs `EndPublication` with the refusal as the reason |
| `asking` | The operator says to look again | `ready` | Runs `LookAtDestination` |
| `asking` | The operator says to leave it | `skipped`, or `published` if people can still get this release here | Runs `EndPublication` with the answer as the reason |
| `refused`, `asking` | Somebody withdraws the release | `ready` | Withdraws the question. The item stays |

## Open questions

1. **Does each destination need a check that installs the release?** The proposal is no. Comparing the digest is enough for the publication. A product that needs more puts such a check between two channels.
2. **How long may a destination be `waiting` before an agent looks into it?** The proposal is never by itself. After a day, the operator knows, and a newer release takes its place anyway.
