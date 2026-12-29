---
type: Architecture
title: Faults of the publication workflow
description: What a pause, a stop, or a failure does to a publication, and the faults of the publication workflow with their scores.
x-afakt-id: 01mb12wmqtf74bekzjvtjf7ar6
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T08:21:49Z"
tags: [afakt, release-management, workflows, architecture]
sidebar: {label: Faults, order: 9}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Faults of the publication workflow

This page says what stops the [publication workflow](index.md) and what can go wrong in it.

## Pause, cancel, and failure

The [common rules](../common-rules.md#pauses-stops-and-cancellation) apply to both workflows. For this one:

- **During a pause,** the workflow stays `ready`. A review by a store goes on, but the release doesn't get out before the end of the pause. A withdrawal takes its usual way, and the operator can ask for a new one.
- **After a stop of everything,** no write begins, [not even for a withdrawal](conditions.md#conditions-for-a-withdrawal) from before the stop. Nobody can take back a call that's under way. The workflow reads the destination, and the answer to the operator lists each such publication.
- **After a cancellation by hand,** the attempt gets its end from what the destination shows.

### After a failure of the workflow

The release workflow starts it again, with the same ID. If an attempt is `running`, the new run begins in `confirming`, and otherwise in `ready`. Both read the destination before they write. No memory of the earlier run is necessary.

## Faults

The [common faults](../../../work-management/workflows/faults.md#common-faults) can happen here too. The scores mean the same as there, and are guesses.

| Fault | Effect | What shows it | Response | Score |
| --- | --- | --- | --- | --- |
| A release goes out with a permission for something else | People get what nobody has allowed, and nobody can take it back | `StartAttempt` and `MayWrite` compare the versions and the digests | Don't write, and wait for the right permission | 4 × 1 = 4, critical |
| The answer to a write never arrives | A second upload fails, or the attempt looks failed although the release is out | `ReadDestination` during the attempt, or the look before the next one | Take over what's there, if the digest is the same, and store the arrival. An attempt that's still `running` does the writes that are missing, and has `succeeded` once the destination shows everything. A `failed` one stays `failed` | 2 × 3 = 6, critical |
| Somebody else has published this version | Users get files that nobody has checked | The comparison of the digests | Don't send anything, and ask the operator | 4 × 1 = 4, critical |
| A withdrawal doesn't get through | People still get a bad release | The look after each attempt | Try until it works, and tell the operator after 15 minutes | 3 × 2 = 6, critical |
| A channel goes back to an older release | Users get an older program, or no update | `ReadDestination`, and the integration's regular comparison | The publication is `waiting` again, and gets another attempt | 2 × 2 = 4 |
| The destination says that it has the release, but users can't install it | The release counts as out, and helps nobody | Only a check that installs it, as a [condition of the next channel](../../publishing.md#channels) | Repair it with a newer release | 2 × 2 = 4 |
| A store publishes by itself, because somebody has changed its setting | A release goes out during a stop | `ReadDestination` finds it offered without a write | Store the arrival, and tell the operator | 3 × 1 = 3 |
| A pause or a stop arrives during a call | One more write happens | The attempt that was in `sending` | Don't begin another one, and list this one in the answer to the operator | 2 × 2 = 4 |
