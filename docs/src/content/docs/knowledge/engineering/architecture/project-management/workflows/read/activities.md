---
type: Architecture
title: Activities and waits of the read workflow
description: What the read workflow calls, what it waits for, and which records it writes.
x-afakt-id: 01mb12wmnwftpbrfv2tt2gz71m
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T07:08:38Z"
tags: [afakt, project-management, integrations, workflows, architecture]
sidebar: {label: Activities and waits, order: 8}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Activities and waits of the read workflow

This page lists what the [read workflow](index.md) calls, what it waits for, and which records it writes.

## Activities

| Activity | What it does | If it runs twice |
| --- | --- | --- |
| `NextToRead` | Reads the integration and its list, and works out the next entry and the rest of the share | It only reads |
| `ReadRecord` | Gets one record from the forge, and stores the answer for `StoreRecord`. For a merged pull, the names of its files come along | It only reads there, and the newer answer counts |
| `StoreRecord` | Compares the versions, and changes afakt's records and the link. It also adds what has to go back, and takes the entry off the list. A [merge of configuration files](storing.md#merges-of-configuration-files) can add a new change, with the pull's targets and permission. It's one transaction | The versions are the same already |
| `CheckRepository` | Reads the repository once, to tell a fault of one record from an outage | It only reads |
| `SetAside` | Gives an entry a later time, and adds one to its failures | The time is there already |

No activity notes a refusal of the credentials, because the [port writes it](../../integration-service/calls.md#errors) to the forge connection or the installation.

## Waits

| It waits for | Ends with | Limit |
| --- | --- | --- |
| An entry | A wake after a new one | None |
| The next entry that it had set aside | A timer | 10 minutes |
| An entry that has failed three times in a row | A wake after a new event or a comparison has renewed it | None. The integration shows the entry |
| An entry that waits for another record | The step that stores or drops that record | None |
| More calls | A timer, with the time from the forge | None. The [comparison](../compare/index.md) has calls of its own |
| The forge, when it's down | A look every minute | [1 hour, and then the operator hears about it](../../../work-management/faults.md#open-questions) |
| The end of a refusal of the credentials | A wake after the port has removed the mark | None. The alarm goes off at once |

## Records

It writes the parts that have come from the forge: pulls, heads, merges, checks, branches, reviews with their verdicts, comments, answers, and links to external records. The change after a [merge of configuration files](storing.md#merges-of-configuration-files) comes from here too, unless an attempt has one already. For an edit of a work item, it goes through the same function as a person's request. It never writes a check of afakt's, a plan, or a verification, and it doesn't approve anything.
