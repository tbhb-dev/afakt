---
type: Architecture
title: Publication workflow
description: How afakt brings one release to one destination, or takes it out again. Covers the permission before the first write, lost answers, refusals, stores, and withdrawals, with the states and moves of the workflow, its activities, waits, faults, and records.
x-afakt-id: 01mb0e8bxwfap90d1c2gqpk8hn
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T08:21:49Z"
tags: [afakt, release-management, workflows, architecture]
sidebar: {label: Publication, order: 2}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Publication workflow

One run of this workflow makes one destination agree with one release. It compares the two, and makes [attempts](../publishing.md#attempts) until the destination has what the release says. After a withdrawal, that means taking the release out of each channel there. Everything here is a proposal.

| | |
| --- | --- |
| Started by | The [release workflow](release.md), as a child, after `OpenPublication` has written the record |
| ID | `publication/PUBLICATION`, with the ID of the publication's record |
| Ends | With the publication `published`, `skipped`, or `withdrawn`. For another channel or a withdrawal, the release workflow starts a new run |
| Starts | Nothing. It writes a question or a work item if it can't go on |

It's the only part of afakt that writes to a destination. No agent takes part in it.

## States

![A publication starts in ready. Once all conditions hold, sending follows, and after each write comes confirming. If the artifacts are there but not the channel, confirming leads back to sending. When the destination shows everything, the publication is published, or withdrawn after a withdrawal. After a failure that can pass, the publication is ready again. If a look then finds that an earlier write has arrived after all, ready leads straight to published or withdrawn. If the destination says no, sending and confirming lead to refused. From there, the publication goes back to ready if its work item is done without a pull, or ends as skipped. Another digest leads from ready or confirming to asking, and the operator's answer to ready or skipped. From ready, the publication is skipped if a newer release takes its place. A run that finds an attempt from before starts in confirming.](./publication.d2)

| State | What happens |
| --- | --- |
| `ready` | The workflow looks at the destination, and waits for the conditions of [a release](#conditions-for-the-start) or [a withdrawal](#conditions-for-a-withdrawal) |
| `sending` | A program does one [write](#the-writes-of-an-attempt), such as sending the artifacts |
| `confirming` | A program reads the destination, or a store has the release in review |
| `refused` | The destination has said no, and a [work item](#after-a-refusal) is open for it |
| `asking` | The operator has a question, for example because [other files are there](#other-files-at-the-destination) |

The record says `waiting` during all five, or `published` if the release is there already and has to get out or into another channel. The newest attempt is `running` in `sending` and `confirming`.

The diagram leaves out how a [withdrawal](#withdrawals) interrupts `refused` and `asking`, and what follows if the destination refuses one. It also leaves out that a publication ends as `published`, and not as `skipped`, if people can already get the release there. The table has both.

## Moves

| From | When | To | What the workflow does |
| --- | --- | --- | --- |
| Start | The destination lacks something that the release says | `ready` | Runs `LookAtDestination` |
| Start | An attempt is `running` | `confirming` | Reads the destination, because nobody knows how far that attempt got |
| `ready` | People can already get the release here, but something is still missing | `ready` | Runs `StoreArrival` at once, also during a pause, and waits for the conditions |
| `ready` | Nothing is missing any more, because an [earlier write](#after-a-failed-attempt) has arrived after all, or a later version has marked this one as bad | `published`, or `withdrawn` after a withdrawal | Runs `StoreArrival` if people can get the release, and then `EndPublication`. That takes no attempt and no permission |
| `ready` | Something is missing, and all conditions hold for [a release](#conditions-for-the-start) or [a withdrawal](#conditions-for-a-withdrawal) | `sending` | Runs `StartAttempt`, and then the first write that's missing |
| `ready` | The version is there with [another digest](#other-files-at-the-destination), and nobody has withdrawn the release | `asking` | Asks the operator, and doesn't send anything |
| `ready` | Nothing can bring it here any more. Each missing channel [no longer takes it](index.md#settled-releases), or a blocker is `skipped`, or the release is `dropped` | `skipped`, or `published` if people can already get it here | Runs `EndPublication` with the reason |
| `ready` | Somebody has withdrawn the release, and the look doesn't find it here, not even in a store's review | `skipped` | Runs `EndPublication` with the reason |
| `sending` | The write is over, or its answer never arrived | `confirming` | Reads the destination |
| `sending` | [`MayWrite`](#before-each-write) says no, or the destination doesn't answer at all | `ready` | Ends the attempt as `failed`, with the cause |
| `sending`, `confirming` | The destination refuses the release | `refused` | Ends the attempt as `failed`, and [writes a work item](#after-a-refusal) |
| `sending`, `confirming` | The destination refuses a withdrawal | `asking` | Ends the attempt as `failed`, and asks the operator |
| `confirming` | The artifacts are there, and the channel or a store's offer is missing | `sending` | Runs `StoreArrival` if people can already get the release. Then it does the next write |
| `confirming` | The destination shows everything that the release says, even if that took only one write | `published` | Runs `StoreArrival`, and then `EndAttempt` with `succeeded` |
| `confirming` | After a withdrawal, no channel here offers the release any more, and it has its mark if the destination knows marks | `withdrawn` | Runs `EndAttempt` with `succeeded` |
| `confirming` | It doesn't show it within the limit | `ready` | Ends the attempt as `failed` |
| `confirming` | It shows another digest | `asking` | Ends the attempt as `failed`, and asks the operator |
| `confirming` | Somebody withdraws the release while a store has it in review | `ready` | Ends the attempt as `failed`, with the withdrawal as the cause. The attempt of the withdrawal takes it back from the store |
| `refused` | The item is `done` without a pull, and no newer release has taken this one's place | `ready` | Looks again |
| `refused` | The item is `done` with a pull | `refused` | Waits for the release with that pull, because these artifacts would only get the same answer |
| `refused` | The item is `dropped`, or a newer release has taken this one's place | `skipped`, or `published` if people can already get it here | Runs `EndPublication` with the refusal as the reason |
| `asking` | The operator says to look again | `ready` | Runs `LookAtDestination` |
| `asking` | The operator says to leave it | `skipped`, or `published` if people can still get this release here | Runs `EndPublication` with the answer as the reason |
| `refused`, `asking` | Somebody withdraws the release | `ready` | Withdraws the question. The item stays |

## Conditions for the start

At most destinations, nobody can take back the first write. The permission has to count at that moment, and not only when somebody gave it. First, `LookAtDestination` reads what's there. In one transaction, `StartAttempt` then checks everything else and writes the attempt as `running`. The first write comes right after it.

**A release can go out under these conditions:**

1. The release is `open` or `released`, and no pause covers its product. afakt isn't in [safe mode](../../fdir/responses.md#safe-mode), and has no [restriction](../../fdir/responses.md#restrictions) on publishing.
2. The evidence from [the requirement](../../../../../../../requirements/server/work-service/release-with-evidence.yaml) is there. That's about the checks of the commits, the verdicts on the pulls, and the artifacts.
3. No earlier release in the line has a higher version, and the notes cover [each break](release.md#notes).
4. The channel's conditions hold for this version of the notes and these artifacts, with the current settings of the product. It also [still takes](index.md#settled-releases) this release. If the channel offers an app to everybody in a store, that includes the operator's yes, [even without such a setting](release.md#channels).
5. Each blocker has the release `published`.
6. It's [this attempt's turn](#one-attempt-at-a-time) at the destination, and nobody has written there through afakt since the look.

If a condition is missing, the publication stays `ready`, and nothing has gone out. Getting the missing verdict or yes is up to the [release workflow](release.md#channels).

### Conditions for a withdrawal

The conditions above are only for a release that goes out. A withdrawal has three of its own. They count for the start of its attempt, and again before each write:

1. The release is `withdrawn`. After an [undone withdrawal](release.md#an-undone-withdrawal), afakt takes nothing more out.
2. It's [this attempt's turn](#one-attempt-at-a-time) at the destination.
3. afakt isn't in [safe mode](../../fdir/responses.md#safe-mode), which a stop of everything starts too. The only exception is a withdrawal that the operator [has asked for since then](../../../../../../../requirements/server/stop-all-work.yaml).

**A pause of the product doesn't hold back a withdrawal,** and neither does a restriction on publishing. Suppose that the operator pauses the releases because of a bad one. They can still withdraw it. Nobody has to give a verdict or a yes for that.

**A stop of everything keeps every write from starting,** also in the middle of a withdrawal. If that one should go on during the stop, the operator asks for it again.

### How long a permission counts

| Permission | Counts until |
| --- | --- |
| The approval of a pull | A later verdict on it asks for changes |
| A verdict on the release | Somebody edits the notes, or withdraws the release |
| The operator's yes | The same, or until the channel gets another destination. Another attempt with the same artifacts doesn't need another yes |
| A check in an environment | The deployment there fails later |
| Time in another channel | Somebody withdraws the release |

- **The yes belongs to the digests.** The [question](../../work-management/questions.md) shows the version, the digest of each artifact, the notes, the channel, and its destinations. `StartAttempt` compares them all.
- **What's already in a channel stays there,** if a permission stops counting. Only a withdrawal takes it out.
- **An edit to a channel's conditions counts at once,** and it needs [a review by somebody else](../index.md#open-questions). Only the operator can remove the need for a yes.

### Before each write

An attempt can have two or more writes, and hours can pass between them. Each activity that writes runs `MayWrite` itself, right before the call, and also before each further try. The answer depends on what the write is for:

| Write for | `MayWrite` says no if |
| --- | --- |
| A release | One of the first four [conditions for the start](#conditions-for-the-start) isn't true any more, or a withdrawal waits for its turn at this destination. A newer release isn't a reason, because an attempt that runs [can finish](release.md#newer-releases) |
| A withdrawal | One of [its own conditions](#conditions-for-a-withdrawal) isn't true any more |

After a no, the attempt ends as `failed`, with the cause. If the cause is a pause, a stop, a withdrawal, or the undoing of one, that doesn't count as a failure. The next attempt sees what's there and goes on with the rest. Because of that, an interruption costs almost nothing.

**Some registries only accept a job of the build system.** The integration then starts that job, and the job asks afakt for `MayWrite` right before its first write (proposed). It gets nothing to send before that.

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
2. **The channel.** Once the artifacts are there, `MoveChannel` points the channel to this release, unless a higher version is in it already. A channel never goes back that way. With 5.2.1 in `stable`, 4.9.3 gets there too, but new users still get 5.2.1. If the destination has an entry for each line, `MoveChannel` compares only within the line.

If a destination can only do both in one call, such as a package registry that needs a tag for each upload, that's one write. All conditions of the channel hold by then.

**After each write, `ReadDestination` looks from the outside.** It compares the digest of what a user would get there. Where that's possible, it reads without afakt's credentials. What the write answered isn't enough. A cache or a slow index can take some minutes, so it looks again until the limit.

**`StoreArrival` marks the moment when the first person can get the release.** It stores the arrival at the publication, and sets an `open` release to `released`, in one transaction. For a registry, the arrival of the artifacts counts, even before a channel points to them. For a store, it's the offer, and not the upload or the approval. If a pause comes between the two writes, the release is `released` while its publication is still `waiting`. `StoreArrival` always runs before the attempt or the publication ends. If the server stops in the meantime, the next look finds the same and stores it.

**Every look can find the arrival,** also these two:

- The look after one write that brought the artifacts and the channel together.
- The look before another attempt, if an earlier write has arrived without an answer.

### Stores

A review by a store is part of the attempt. It ends days later, perhaps during a pause or a stop, or after a withdrawal. For that reason, the store never publishes by itself (proposed). afakt sets each upload so that it waits after the approval. Apple calls that a [manual release](https://developer.apple.com/help/app-store-connect/manage-your-apps-availability/select-an-app-store-version-release-option/), and Google [managed publishing](https://support.google.com/googleplay/android-developer/answer/9859654).

- **After the store's approval,** offering the release is one more write, with its own `MayWrite`.
- **During the review,** the attempt is `running`. A newer release waits, because the store has the older one until it answers.
- **A store makes files of its own** from an upload. `ReadDestination` compares the version and the number of the build there, and not the digest.

### After a failed attempt

| Cause | What follows |
| --- | --- |
| The destination was down, or too slow | Another attempt after a minute, and then twice as long each time, up to an hour. After a day, the operator gets a message |
| A pause, a stop, or a withdrawal of another release | Another attempt as soon as the conditions hold |
| The destination refuses afakt's credentials | [The operator gets a message](../../../../../../../requirements/server/integration-service/refused-credentials.yaml) at once. The next attempt comes after they've replaced them |
| The destination refuses the release | The [work item](#after-a-refusal). Trying again wouldn't help |

Each one begins with a look at the destination, so a lost answer doesn't lead to a second upload. If that look finds everything in place, there's no further attempt. The publication stores the arrival and is `published`, and the last attempt stays `failed`. The publications at other destinations go on in the meantime.

### After a refusal

`OpenItem` writes a work item with the reasons of the destination as its origin. In its [own workflow](../../work-management/workflows/work-item.md), an agent completes the text. Does the code need a repair, or does somebody have to do something, such as accept new terms? The agent finds that out. After a review of the text, the item [waits for the operator's yes](index.md#work-items-from-these-workflows).

- **If it's the code,** the repair gets into a newer release. This publication ends once that one takes its place.
- **If a person has to do something,** the result of the item is [their action](../../work-management/workflows/work-item.md#a-persons-action). They get a question for it. After the answer “done”, the item only needs its verification, and is `done` without a pull. This workflow then tries once more, and needs all conditions again.

A withdrawal that a destination refuses goes to the operator at once, and not to an item. They can take the release out by hand, or leave it there.

### Other files at the destination

If the destination has this version with another digest, somebody else may have published there. afakt [doesn't send anything](../../../../../../../requirements/server/integration-service/version-stays-the-same.yaml) then. The operator gets a question with both digests, and with the recommendation to leave this destination out and to release the next version.

If the other digest shows up after afakt's own write, the recommendation is a withdrawal of the release.

## Withdrawals

A withdrawal changes the goal. From the moment of the request, `MayWrite` refuses every other write for the release. Then the attempts for the withdrawal begin, under [conditions of their own](#conditions-for-a-withdrawal):

| The destination can | What the attempt does |
| --- | --- |
| Move a channel | `MoveChannel` points it to the highest version that was in this channel here and isn't withdrawn. Without one, it removes the entry |
| Mark a version | `MarkVersion` marks it, with the reason from the notes |
| Take a release back from its review | `TakeBack` does that before everything else |
| None of these, because only a later version can say it | There's none yet. The publication [gives up its turn](#one-attempt-at-a-time) and waits for the release with the repair. It's `withdrawn` once that one is there and says so |

A destination can have more than one of these. The artifacts stay in each case, because [only the operator can delete them](../releases.md#who-decides).

- **The digest doesn't matter here.** Whoever has put this version there, nobody should get it.
- **If the destination still offers the release after 15 minutes,** the operator gets a message with its address and the reason. The attempts go on. At first, a minute passes between two of them, and later five.
- **There's no last try.** The attempts end once no channel here offers the release any more, and the version has its mark if the destination knows marks. Before that, only the operator can end them, by saying to leave it there.

A deployment of the release isn't a publication. [The server opens a change](../../change-management/environments.md#environments) for each environment where it runs.

## Activities

| Activity | What it does | If it runs twice |
| --- | --- | --- |
| `ReadPublication` | Reads the publication with its release, attempts, blockers, and the other publications at this destination | It only reads |
| `LookAtDestination`, `ReadDestination` | Read what the destination has: versions, digests, channels, and marks. The second one compares that with the goal of the attempt | They only read |
| `StartAttempt` | Checks the conditions for [a release](#conditions-for-the-start) or [a withdrawal](#conditions-for-a-withdrawal), and writes the attempt | It finds the attempt that's `running` |
| `MayWrite` | Says whether the [next write](#before-each-write) may begin | It only reads |
| `SendArtifacts` | Sends the artifacts that are missing | It looks first, and finds them |
| `MoveChannel` | Points a channel to this release, or after a withdrawal to an earlier one | It points there already |
| `MarkVersion`, `TakeBack` | Mark a version as bad, or take it back from a review | It has the mark, or isn't in review any more |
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
| A verdict, a yes, or another condition | A wake after it | None here. The [release workflow](release.md#signals-and-waits) has the limit |
| A blocker | A wake after its end | None, because it has limits of its own |
| Its turn at the destination | A wake after the end of the other attempt | 1 hour, and then afakt tells somebody |
| A destination that's down | Another attempt | 1 day, or 15 minutes for a withdrawal, and then afakt tells the operator |
| The result of a write | Another look, every minute | 15 minutes, or 1 day for a store. Then the attempt has `failed` |
| The review by a store | A wake, or a look every hour | 7 days, and then afakt tells the operator |
| A work item after a refusal | A wake after its end | None, because it has limits of its own |
| An answer | A wake after it | 1 day |
| The later version that marks this one as bad | A wake after its publication | 15 minutes, and then afakt tells the operator |

The numbers are first guesses, except for the 15 minutes of a withdrawal and the day for a destination that's down. Those come from [the model](../publishing.md#withdrawals).

Between two attempts, the workflow sometimes starts over with an empty history. The release workflow still gets its result.

## Pause, cancel, and failure

The [overview](index.md#pauses-stops-and-cancellation) has the rules for both workflows. For this one:

- **During a pause,** the workflow stays `ready`. A review by a store goes on, but the release doesn't get out before the end of the pause. A withdrawal takes its usual way, and the operator can ask for a new one.
- **After a stop of everything,** no write begins, [not even for a withdrawal](#conditions-for-a-withdrawal) from before the stop. Nobody can take back a call that's under way. The workflow reads the destination, and the answer to the operator lists each such publication.
- **After a cancellation by hand,** the attempt gets its end from what the destination shows.

### After a failure of the workflow

The release workflow starts it again, with the same ID. If an attempt is `running`, the new run begins in `confirming`, and otherwise in `ready`. Both read the destination before they write. No memory of the earlier run is necessary.

## Records

It writes each attempt with its state and cause, the state and the channels of the publication, and the time when people could first get the release. It also writes its questions and work items. Of the release, it only ever sets the state `released`. It never changes the notes, the artifacts, or another publication.

## Faults

The [common faults](../../work-management/workflows/index.md#common-faults) can happen here too. The scores mean the same as there, and are guesses.

| Fault | Effect | What shows it | Response | Score |
| --- | --- | --- | --- | --- |
| A release goes out with a permission for something else | People get what nobody has allowed, and nobody can take it back | `StartAttempt` and `MayWrite` compare the versions and the digests | Don't write, and wait for the right permission | 4 × 1 = 4, critical |
| The answer to a write never arrives | A second upload fails, or the attempt looks failed although the release is out | The look before each attempt | Take over what's there, if the digest is the same, and store the arrival | 2 × 3 = 6, critical |
| Somebody else has published this version | Users get files that nobody has checked | The comparison of the digests | Don't send anything, and ask the operator | 4 × 1 = 4, critical |
| A withdrawal doesn't get through | People still get a bad release | The look after each attempt | Try until it works, and tell the operator after 15 minutes | 3 × 2 = 6, critical |
| A channel goes back to an older release | Users get an older program, or no update | `ReadDestination`, and the integration's regular comparison | The publication is `waiting` again, and gets another attempt | 2 × 2 = 4 |
| The destination says that it has the release, but users can't install it | The release counts as out, and helps nobody | Only a check that installs it, as a [condition of the next channel](../publishing.md#channels) | Repair it with a newer release | 2 × 2 = 4 |
| A store publishes by itself, because somebody has changed its setting | A release goes out during a stop | `ReadDestination` finds it offered without a write | Store the arrival, and tell the operator | 3 × 1 = 3 |
| A pause or a stop arrives during a call | One more write happens | The attempt that was in `sending` | Don't begin another one, and list this one in the answer to the operator | 2 × 2 = 4 |

## Open questions

1. **Does each destination need a check that installs the release?** The proposal is no. Comparing the digest is enough for the publication. A product that needs more puts such a check between two channels.
2. **How long may a destination be `waiting` before an agent looks into it?** The proposal is never by itself. After a day, the operator knows, and a newer release takes its place anyway.
