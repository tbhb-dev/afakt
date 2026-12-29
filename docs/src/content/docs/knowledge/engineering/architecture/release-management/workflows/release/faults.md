---
type: Architecture
title: Faults of the release workflow
description: What a pause, a stop, or a failure does to a release, and the faults of the release workflow with their scores.
x-afakt-id: 01mb12wmq9e5zsa29gzpcvtwtb
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T08:21:49Z"
tags: [afakt, release-management, workflows, architecture]
sidebar: {label: Faults, order: 9}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Faults of the release workflow

This page says what stops the [release workflow](index.md) and what can go wrong in it.

## Pause, cancel, and failure

The [common rules](../common-rules.md#pauses-stops-and-cancellation) apply to both workflows. For this one:

- **During a pause,** a build that runs can finish, and the workflow stores its artifacts. Withdrawals go on, and new ones can start.
- **After a stop of everything,** a build may still run at the build system. It can't publish anything. Withdrawals wait too, except for those that the operator asks for after that.
- **After a failure,** the next run reads the records and takes the state that follows from them. It finds a build by its key, and an agent by its ID. If that agent's launch still runs, the new run waits for its end.

## Faults

The [common faults](../../../work-management/workflows/faults.md#common-faults) can happen here too. The scores mean the same as there, and are guesses.

| Fault | Effect | What shows it | Response | Score |
| --- | --- | --- | --- | --- |
| A result of the first build arrives after the second has started | One version has two sets of artifacts | `StoreArtifacts` compares the number of the try | Ignore it. Only the newest try counts | 3 × 1 = 3 |
| The build system never reports | The release waits, and later ones of the line too | The build is past its limit | Look at the build system. Tell somebody, and don't start a second build before the first is over | 2 × 2 = 4 |
| A pull breaks something and doesn't say so | Users of a library get a broken build from a small update | The comparison of the interface, or the reviewer if a channel requires one | [Correct the version](build-and-notes.md#a-wrong-version). If it's out already, withdraw it | 3 × 3 = 9, critical |
| The notes contain a secret from the text of a pull | Everybody can read it | `CheckNotes` searches for secrets, as the checks of a commit do | Refuse the notes, and tell the operator. Only a new secret helps | 4 × 1 = 4, critical |
| The release never meets a condition of a channel, for example because it failed in the test environment | The release waits | The wait is past its limit | Tell somebody. A newer release takes its place | 1 × 3 = 3 |
| The server ends between the withdrawal and the first publication workflow | A bad release stays out | The look at everything that isn't settled | Start the workflow, which starts in `withdrawing` | 3 × 1 = 3 |
