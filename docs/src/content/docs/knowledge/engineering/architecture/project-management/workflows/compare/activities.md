---
type: Architecture
title: Activities and waits of the comparison workflow
description: What the comparison workflow calls, what it waits for, and which records it writes.
x-afakt-id: 01mb12wmp8fb2bw5z1ma6hc9an
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T07:08:38Z"
tags: [afakt, project-management, integrations, workflows, architecture]
sidebar: {label: Activities and waits, order: 8}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Activities and waits of the comparison workflow

This page lists what the [comparison workflow](index.md) calls, what it waits for, and which records it writes.

## Activities

| Activity | What it does | If it runs twice |
| --- | --- | --- |
| `NextRepository` | Reads the integration, its repositories, their cursors, and what's due only once a day | It only reads |
| `ListChanges` | Gets one list from the forge, page by page, and stores it for `NoteDifferences`. It sends a heartbeat with each page | It starts again with the first page |
| `NoteDifferences` | Compares the lists with afakt's records. One transaction adds the entries to the list to read and moves the cursor | It finds the entries |
| `NoteOwnChanges` | Compares the versions of [afakt's own records](requests.md#afakts-side) with the last ones outside, and adds entries to the list of changes to send | It finds the entries |
| `ReadRules`, `StoreRules` | Read the branch rules, and store what they require. `StoreRules` also writes the question about a missing rule | They find the same rules and the same question |
| `FinishComparison` | Writes when the comparison began and ended | The times are there already |

The port writes a refusal of the credentials itself, as [for Read](../read/activities.md#activities).

**An incomplete list is an error, and never a short list.** `ListChanges` has to get to the last page before anything counts. Otherwise, each pull on a missing page would look as if it had closed. Even then, the comparison only adds an entry, and Read asks for the pull itself.

## Waits

| It waits for | Ends with | Limit |
| --- | --- | --- |
| The next comparison | A timer | 10 minutes after the last one began |
| The forge, when it's down or allows no more calls | The time from the forge, or a look every minute | [1 hour, and then the operator hears about it](../../../work-management/faults.md#open-questions) |
| The end of a refusal of the credentials | A wake after the port has removed the mark | None. The alarm goes off at once |

## Records

It writes entries on both lists, the cursors, the times of the comparison and of the looks that are due once a day, and what the branch rules require. If a [rule is missing](requests.md#rules-of-the-target-branches), the question to the operator comes from here too. That's the only record of work that it writes. It never writes a pull, an item, or anything else that it compares.
