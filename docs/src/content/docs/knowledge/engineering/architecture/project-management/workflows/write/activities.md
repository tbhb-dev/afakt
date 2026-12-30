---
type: Architecture
title: Activities and waits of the write workflow
description: What the write workflow calls, what it waits for, and which records it writes.
x-afakt-id: 01mb12wmpmfbqtj7v2g03msc22
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T07:08:38Z"
tags: [afakt, project-management, integrations, workflows, architecture]
sidebar: {label: Activities and waits, order: 8}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Activities and waits of the write workflow

This page lists what the [write workflow](index.md) calls, what it waits for, and which records it writes.

## Activities

| Activity | What it does | If it runs twice |
| --- | --- | --- |
| `NextToWrite` | Reads the integration, the list, and safe mode | It only reads |
| `CompareOutside` | Reads the record on the forge, or looks for afakt's ID there. It checks the text, and says what to write | It only reads |
| `WriteChange` | Reads the switch for safe mode, and makes one call to the forge if it's off | It first looks for the result of an earlier try, as for [each change](sending.md#each-change-once) |
| `StoreWritten` | Stores the link and the version, and takes the entry off the list, in one transaction | They're there already |
| `CheckRepository`, `SetAside` | The same as [for Read](../read/activities.md#activities) | |
| `RefuseEntry` | Marks an entry as `Refused`, and tells the operator if they have to act | It has the mark already |

The port writes a refusal of the credentials itself, as [for Read](../read/activities.md#activities).

## Waits

| It waits for | Ends with | Limit |
| --- | --- | --- |
| An entry | A wake after a new one | None |
| Read, after a change outside | A wake once afakt has the change | None. The entry is due again after 10 minutes anyway |
| The next entry that it had set aside | A timer | 10 minutes |
| More calls | A timer, with the time from the forge | None |
| The forge, when it's down | A look every minute | [1 hour, and then the operator hears about it](../../../work-management/faults.md#open-questions) |
| The end of safe mode | A wake after it | None. The operator ends it |
| The end of a refusal of the credentials | A wake after the port has removed the mark | None. The alarm goes off at once |

## Records

It writes the links to external records, each with the last version that it wrote. The state of its entries comes from here too. The records themselves belong to others, and it never changes one.
