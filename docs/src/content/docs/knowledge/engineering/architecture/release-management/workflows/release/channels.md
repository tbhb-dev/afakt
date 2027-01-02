---
type: Architecture
title: Channels and withdrawals in the release workflow
description: How the release workflow offers a release to each channel, and how somebody drops or withdraws one.
x-afakt-id: 01mb12wmq1es3bbrm0r6qht6vf
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T08:21:49Z"
tags: [afakt, release-management, workflows, architecture]
sidebar: {label: Channels and withdrawals, order: 2}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Channels and withdrawals in the release workflow

This page says how a release in the [release workflow](index.md) gets into its channels, and out of them again.

## Channels

With each wake, `ReadRelease` lists for every channel of the product which [conditions](../../publishing.md#channels) don't hold yet. The workflow gets them, the cheapest first:

| Condition | What the workflow does |
| --- | --- |
| Some time in another channel | Sets a timer |
| A check that passed in an environment | Waits for a wake. The [deployment](../../../change-management/environments.md#deployments) there isn't its work |
| A verdict | Opens a [review](../../../work-management/workflows/review/index.md) of the commits and the notes |
| A person's yes | [Asks](../../../work-management/workflows/question/index.md), once every other condition holds. Nobody then decides about a release that isn't going out anyway |

**A channel that offers an app to everybody in a store needs the operator's yes,** even if its settings don't list any condition. Only the operator [can remove that need](../../releases.md#who-decides), and leaving the settings empty doesn't.

As soon as a channel has everything, the workflow starts the publication workflow for each destination there. It doesn't wait for other channels. The decision whether the release may go out comes later, [right before the first write](../publication/conditions.md#conditions-for-the-start).

**After a no, the channel doesn't take this release any more.** The next one asks again, with the earlier answer next to the question.

### Newer releases

A newer release of the same line takes the place of an older one in a channel **once it meets the conditions of that channel itself** (proposed). Before that, the older one goes on.

- **The older one gets nothing new there.** Its review and its question for this channel end as `Withdrawn`. A publication that still waits for it ends as `skipped`, or as `published` if people can already get the release at that destination. It ends as `withdrawn` if the version there still has the [mark](../publication/attempts.md#the-writes-of-an-attempt) of an undone withdrawal.
- **An attempt that runs can finish.** That includes a review by a store.
- **Another line isn't affected.** 4.9.3 never takes the place of 5.2.1, and the other way around.

If this happens in each of its channels before anybody has the older release, it's `dropped`.

## Drop or withdraw

| When | What's possible |
| --- | --- |
| No destination can have it. There was no [attempt](../../publishing.md#attempts) yet, or after the last one, each destination has shown that nothing is there | Dropping it. A request to withdraw it does the same |
| A destination has it, or could have it, because an attempt runs or nobody has looked since | Only a [withdrawal](../../publishing.md#withdrawals). The work service refuses to drop it |

An attempt can fail although the destination has the files, and a failure alone isn't enough to drop the release. The rule is the same for a person and for `DropRelease`. Both that and the [start of an attempt](../publication/conditions.md#conditions-for-the-start) are transactions on the record of the release, so only the first of the two succeeds.

### A withdrawal

With the request, the release is `withdrawn` at once, and has a reason. That already stops every attempt to put it somewhere else, because [no further write](../publication/conditions.md#before-each-write) gets a permit. The workflow then does this:

1. It starts the publication workflow for each destination that may have the release. If one runs already, it gets a wake. Then each of them [takes the release out](../publication/attempts.md#withdrawals).
2. `OpenDefects` writes a `Defect` for each product whose newest release has the bad code, unless there's one already. That includes the product itself, as long as its branch has the code. Work on them [waits for the operator's yes](../index.md#work-items-from-these-workflows), and the withdrawal doesn't.
3. `WarnUsers` adds the reason to the notes in a fixed form, with the versions, the effect, and the way out.

Another release of the factory can contain the withdrawn one, such as an app with the library inside. Its `Defect` says so, and the agent that works on it can request a withdrawal there as well. This workflow doesn't. The app may never use the bad part.

### An undone withdrawal

A withdrawal can turn out to be a mistake. The operator can undo it, or a [change](../../../change-management/index.md) with its review. The release is `released` again, or `open` if no destination ever had it. In the same transaction, the warning of `WarnUsers` goes out of the notes. With the next wake, this workflow starts in `offering`.

**Every verdict and every yes from before the withdrawal is void.** The release needs them again for each channel, and otherwise an undo would get around them.

**Until then, a registry also keeps its warning or yank.** As soon as a channel has everything again, the publication workflow [takes the mark off](../publication/attempts.md#the-writes-of-an-attempt), and then moves the channel. If a newer release has taken this one's place in the meantime, nothing goes out, and the mark stays (proposed).
