---
type: Architecture
title: Attempts and withdrawals in the publication workflow
description: How one attempt writes to a destination, and how a withdrawal works. Covers failures and refusals too.
x-afakt-id: 01mb12wmqhfh48qm95a408dwgf
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T08:21:49Z"
tags: [afakt, release-management, workflows, architecture]
sidebar: {label: Attempts and withdrawals, order: 2}
x-afakt-relations:
  describes:
    - ../../../../../../../../requirements/server/integration-service/refused-credentials.yaml
    - ../../../../../../../../requirements/server/integration-service/version-stays-the-same.yaml
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Attempts and withdrawals in the publication workflow

This page says how the [publication workflow](index.md) writes to a destination, and how it takes a release out.

## One attempt at a time

At one destination, only one attempt of a product runs at a time, across all its releases. Two of them could otherwise move the same channel, and the older release could win.

| Who comes first | |
| --- | --- |
| A withdrawal | Before everything else. An attempt that runs ends at its next `MayWrite`. If it only waits for a store, the withdrawal doesn't wait for it |
| Everything else | The newest release of each line, in the order in which the publications got `ready` |

**A withdrawal that has failed doesn't hold up the others** until its next try. Often, the release with the repair is what waits, and it helps users more.

**A withdrawal that needs a later version gives up its turn.** In a repository of Go modules, for example, only the release with the repair can [retract](https://go.dev/ref/mod#go-mod-file-retract) the bad one. Until that one is there, the withdrawal has no attempt and doesn't wait for a turn. Otherwise, the two would wait for each other.

## The writes of an attempt

1. **The artifacts.** `SendArtifacts` takes them from afakt's storage by their digest, and compares the files with it before it sends them. If an artifact is there already with the same digest, it skips that one.
2. **The mark,** only after an [undone withdrawal](../release/channels.md#an-undone-withdrawal). `RemoveMark` takes off the warning or the yank that the withdrawal has left on this version. Until then, it counts as something that's missing. This is a write for a release, so it needs [the permission for one](conditions.md#before-each-write).
3. **The channel.** Once the artifacts are there without such a mark, `MoveChannel` points the channel to this release, unless a higher version is in it already. A channel never goes back that way. With 5.2.1 in `stable`, 4.9.3 gets there too, but new users still get 5.2.1. If the destination has an entry for each line, `MoveChannel` compares only within the line.

**A package registry does both at once.** Each upload to npm has a tag, and elsewhere the version itself can say the channel. `SendArtifacts` then sets the channel in the same write, and all conditions of the channel hold by then. If a higher version is in it already, the upload gets a tag for its line instead (proposed). `MoveChannel` is only for another channel later.

**Some marks are in a later version,** such as a retraction in a Go module. `RemoveMark` can't take one off, so the publication doesn't wait for that. The mark goes away with the next version that leaves it out (proposed).

**After each write, `ReadDestination` looks from the outside.** It compares the digest of what a user would get there. Where that's possible, it reads without afakt's credentials. What the write answered isn't enough. A cache or a slow index can take some minutes, so it looks again until the [limit](activities.md#signals-and-waits). If it finds everything while the attempt is still `running`, the attempt has `succeeded`, even if the write itself never got an answer.

**`StoreArrival` marks the moment when the first person can get the release.** It stores the arrival at the publication, and sets an `open` release to `released`, in one transaction. For a registry, the arrival of the artifacts counts, even before a channel points to them. For a store, it's the offer, and not the upload or the approval. If a pause comes between the two writes, the release is `released` while its publication is still `waiting`. `StoreArrival` always runs before the attempt or the publication ends. If the server stops in the meantime, the next look finds the same and stores it.

**Every look can find the arrival,** also these two:

- The look after one write that brought the artifacts and the channel together.
- The look before another attempt, if a write has arrived only after its own attempt had `failed`.

### Stores

A review by a store is part of the attempt. It ends days later, perhaps during a pause or a stop, or after a withdrawal. For that reason, the store never publishes by itself (proposed). afakt sets each upload so that it waits after the approval. Apple calls that a [manual release](https://developer.apple.com/help/app-store-connect/manage-your-apps-availability/select-an-app-store-version-release-option/), and Google [managed publishing](https://support.google.com/googleplay/android-developer/answer/9859654).

- **After the store's approval,** offering the release is one more write, with its own `MayWrite`.
- **During the review,** the attempt is `running`. A newer release waits, because the store has the older one until it answers.
- **A store makes files of its own** from an upload. `ReadDestination` compares the version and the number of the build there, and not the digest.

### After a failed attempt

| Cause | What follows |
| --- | --- |
| The destination was down, or too slow | Another attempt after a minute, and then twice as long each time, up to an hour. After a day, the operator gets a message |
| A pause, a stop, a restriction, or a withdrawal of another release | Another attempt as soon as the conditions hold |
| The destination refuses afakt's credentials | [The operator gets a message](../../../../../../../../requirements/server/integration-service/refused-credentials.yaml) at once. The next attempt comes after they've replaced them |
| The destination refuses the release | The [work item](#after-a-refusal). Trying again wouldn't help |

Each one begins with a look at the destination, so a lost answer doesn't lead to a second upload. If that look finds everything in place, the confirmation comes too late for the last attempt, which stays `failed`. There's no further one. The publication stores the arrival and is `published`. The publications at other destinations go on in the meantime.

### After a refusal

`OpenItem` writes a work item with the reasons of the destination as its origin. In its [own workflow](../../../work-management/workflows/work-item/index.md), an agent completes the text. Does the code need a repair, or does somebody have to do something, such as accept new terms? The agent finds that out. After a review of the text, the item [waits for the operator's yes](../index.md#work-items-from-these-workflows).

- **If it's the code,** the repair gets into a newer release. This publication ends once that one takes its place.
- **If a person has to do something,** the result of the item is [their action](../../../work-management/workflows/work-item/verification.md#a-persons-action). It files a request of the kind `Action` for it. Once that's `Fulfilled`, the item only needs its verification, and is `Done` without a pull. This workflow then tries once more, and needs all conditions again.

A withdrawal that a destination refuses goes to the operator at once, and not to an item. They can take the release out by hand, or leave it there.

### Other files at the destination

If the destination has this version with another digest, somebody else may have published there. afakt [doesn't send anything](../../../../../../../../requirements/server/integration-service/version-stays-the-same.yaml) then. The operator gets a question with both digests, and with the recommendation to leave this destination out and to release the next version.

If the other digest shows up after afakt's own write, the recommendation is a withdrawal of the release.

## Withdrawals

A withdrawal changes the goal. From the moment of the request, `MayWrite` refuses every other write for the release. Then the attempts for the withdrawal begin, under [conditions of their own](conditions.md#conditions-for-a-withdrawal):

| The destination can | What the attempt does |
| --- | --- |
| Move a channel | `MoveChannel` points it to the highest version that was in this channel here and isn't withdrawn. Without one, it removes the entry |
| Mark a version | `MarkVersion` marks it, with the reason from the notes |
| Take a release back from its review | `TakeBack` does that before everything else |
| None of these, because only a later version can say it | There's none yet. The publication [gives up its turn](#one-attempt-at-a-time) and waits for the release with the repair. It's `withdrawn` once that one is there and says so |

A destination can have more than one of these. The artifacts stay in each case, because [only the operator can delete them](../../releases.md#who-decides).

- **The digest doesn't matter here.** Whoever has put this version there, nobody should get it.
- **If the destination still offers the release after 15 minutes,** the operator gets a message with its address and the reason. The attempts go on. At first, a minute passes between two of them, and later five.
- **There's no last try.** The attempts end once no channel here offers the release any more, and the version has its mark if the destination knows marks. Before that, only the operator can end them, by saying to leave it there.

A deployment of the release isn't a publication. [The server opens a change](../../../change-management/environments.md#environments) for each environment where it runs.
