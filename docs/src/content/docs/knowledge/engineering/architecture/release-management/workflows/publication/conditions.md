---
type: Architecture
title: Conditions in the publication workflow
description: What has to be true before a release goes out or a withdrawal starts, and what afakt checks before each write.
x-afakt-id: 01mb12wmqdef2bmwxbmr9kmnxh
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T08:21:49Z"
tags: [afakt, release-management, workflows, architecture]
sidebar: {label: Conditions, order: 1}
x-afakt-relations:
  describes:
    - ../../../../../../../../requirements/server/work-service/release-with-evidence.yaml
    - ../../../../../../../../requirements/server/stop-all-work.yaml
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Conditions in the publication workflow

This page says what the [publication workflow](index.md) needs before it writes to a destination.

## Conditions for the start

At most destinations, nobody can take back the first write. The permission has to count at that moment, and not only when somebody gave it. First, `LookAtDestination` reads what's there. In one transaction, `StartAttempt` then checks everything else and writes the attempt as `running`. The first write comes right after it.

**A release can go out under these conditions:**

1. The release is `open` or `released`, and no pause covers its product. afakt isn't in [safe mode](../../../fdir/responses.md#safe-mode), and has no [restriction](../../../fdir/responses.md#restrictions) on publishing.
2. The evidence from [the requirement](../../../../../../../../requirements/server/work-service/release-with-evidence.yaml) is there. That's about the checks of the commits, the verdicts on the pulls, and the artifacts.
3. No earlier release in the line has a higher version, and the notes cover [each break](../release/build-and-notes.md#notes).
4. The channel's conditions hold for this version of the notes and these artifacts, with the current settings of the product. It also [still takes](../index.md#settled-releases) this release. If the channel offers an app to everybody in a store, that includes the operator's yes, [even without such a setting](../release/channels.md#channels).
5. Each blocker has the release `published`.
6. It's [this attempt's turn](attempts.md#one-attempt-at-a-time) at the destination, and nobody has written there through afakt since the look.

If a condition is missing, the publication stays `ready`, and nothing has gone out. Getting the missing verdict or yes is up to the [release workflow](../release/channels.md#channels).

### Conditions for a withdrawal

The conditions above are only for a release that goes out. A withdrawal has four of its own. They count for the start of its attempt, and again before each write:

1. The release is `withdrawn`. After an [undone withdrawal](../release/channels.md#an-undone-withdrawal), afakt takes nothing more out.
2. It's [this attempt's turn](attempts.md#one-attempt-at-a-time) at the destination.
3. afakt isn't in [safe mode](../../../fdir/responses.md#safe-mode), which a stop of everything starts too. The only exception is a withdrawal that the operator [has asked for since then](../../../../../../../../requirements/server/stop-all-work.yaml).
4. afakt has no [restriction](../../../fdir/responses.md#restrictions) on withdrawing. That's a [function of its own](../gaps.md#gaps-in-other-areas), apart from publishing.

**A pause of the product doesn't hold back a withdrawal,** and neither does a restriction on publishing. Suppose that the operator pauses the releases because of a bad one. They can still withdraw it. Nobody has to give a verdict or a yes for that.

**A stop of everything keeps every write from starting,** also in the middle of a withdrawal. If that one should go on during the stop, the operator asks for it again.

### How long a permission counts

| Permission | Counts until |
| --- | --- |
| The approval of a pull | A later verdict on it asks for changes, somebody [dismisses the approval on the forge](../../../project-management/workflows/read/storing.md#approvals), or the [criteria of one of its work items change](../../../work-management/reviews.md#verdicts) |
| A verdict on the release | Somebody edits the notes, or withdraws the release |
| The operator's yes | The same, or until the channel gets another destination. Another attempt with the same artifacts doesn't need another yes |
| A check in an environment | The deployment there fails later |
| Time in another channel | Somebody withdraws the release |

- **The yes belongs to the digests.** The [question](../../../work-management/questions.md) shows the version, the digest of each artifact, the notes, the channel, and its destinations. `StartAttempt` compares them all.
- **What's already in a channel stays there,** if a permission stops counting. Only a withdrawal takes it out.
- **An edit to a channel's conditions counts at once,** and it needs [a review by somebody else](../../index.md#open-questions). Only the operator can remove the need for a yes.

### Before each write

An attempt can have two or more writes, and hours can pass between them. Each activity that writes runs `MayWrite` itself, right before the call, and also before each further try. The answer depends on what the write is for:

| Write for | `MayWrite` says no if |
| --- | --- |
| A release | One of the first four [conditions for the start](#conditions-for-the-start) isn't true any more, or a withdrawal waits for its turn at this destination. A newer release isn't a reason, because an attempt that runs [can finish](../release/channels.md#newer-releases) |
| A withdrawal | One of [its own conditions](#conditions-for-a-withdrawal) isn't true any more |

After a no, the attempt ends as `failed`, with the cause. If the cause is a pause, a stop, a restriction, a withdrawal, or the undoing of one, that doesn't count as a failure. The next attempt sees what's there and goes on with the rest. Because of that, an interruption costs almost nothing.

**Some registries only accept a job of the build system.** The integration then starts that job, and the job asks afakt for `MayWrite` right before its first write (proposed). It gets nothing to send before that.
