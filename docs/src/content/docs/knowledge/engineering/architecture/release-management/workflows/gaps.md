---
type: Architecture
title: Gaps in the model behind the release management workflows
description: What the workflows of release management still need from the release model and from other areas.
x-afakt-id: 01mb12wmvze3va0gr1ta6j311j
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T08:21:49Z"
tags: [afakt, release-management, workflows, architecture]
sidebar: {label: Gaps in the model, order: 12}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Gaps in the model behind the release management workflows

This page says what the [workflows of release management](index.md) still need from other designs.

## Gaps in the model

The workflows need more than the [release model](../index.md) has today. Each is a proposal, with its reason on the page.

| Gap | Proposal |
| --- | --- |
| When does a newer release [take the place](release/channels.md#newer-releases) of an older one? | Once it meets the conditions of that channel itself. Suppose that existing were enough. A product with a release every hour would then never get one into a channel that needs a day |
| Can somebody drop a release after its [first attempt](release/channels.md#drop-or-withdraw)? | Only once each destination has shown that nothing is there. Until then, there's only a withdrawal, even for a release that's still `open` |
| What does a [yes](publication/conditions.md#how-long-a-permission-counts) cover? | The version, the digest of each artifact, the notes, the channel, and its destinations. The question has each of them in its subject |
| What does a release do if its [commits need a repair](release/build-and-notes.md#proof-for-the-commits)? | afakt drops it once the repair has merged. The next one opens in the same transaction, and [replaces it](index.md#who-opens-a-release) |
| How does afakt correct a [wrong `semantic` version](release/build-and-notes.md#a-wrong-version)? | The pull gets a corrected answer to whether it breaks or adds something. afakt drops the release, or closes its other channels, and the next one counts from there |
| How does an attempt end that [a pause has interrupted](publication/conditions.md#before-each-write)? | As `failed`, with the pause as its cause. That doesn't count as a failure |
| Who may [undo a withdrawal](release/channels.md#an-undone-withdrawal)? | The operator, or a change with its review. The release is `released` again, and needs each verdict and yes anew |
| What covers a pause of a release? | The one of its product. A release has none of its own |
| Where does the next launch find the agent that wrote the notes? | The release has a field for it, as an item has for its plan |

### Gaps in other areas

| Gap | Proposal |
| --- | --- |
| Who gets a pull judged that [merged without its verdict](release/build-and-notes.md#proof-for-the-commits)? | The [pull workflow](../../work-management/workflows/pull/index.md), because it's the only starter of reviews for a head. It opens that review before it ends, and a finding that blocks becomes a `defect` |
| What does the [reviewer of a release](../../work-management/workflows/review/reviewers.md#inputs-for-the-reviewer) get? | The version and the one before it, the notes, the pulls with their work items, and for a library, the comparison of its interface |
| How does the release workflow learn that a check passed in an environment? | The work service sends a wake to each release that waits for it, as for any other [wait](../../work-management/waiting.md) |
| Which kinds of wait are missing? | The review by a store, with a limit of 7 days, and the turn at a destination, with 1 hour |
| Which [function](../../fdir/responses.md#restrictions) does the permit for a write belong to? | A new one, `publish`. It needs the records and the credentials. A withdrawal has its own, `withdraw`, so a restriction on publishing [doesn't hold it back](publication/conditions.md#conditions-for-a-withdrawal) |
