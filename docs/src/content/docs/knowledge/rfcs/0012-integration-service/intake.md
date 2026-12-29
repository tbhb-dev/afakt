---
type: RFC Page
title: Intake and lists
description: How an external event becomes an entry on the list to read, which tables the integration service has, and what it may write.
x-afakt-id: 01mb1wabr4ffsvvz9mx4ahbjcr
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-29T21:46:00Z"
x-afakt-relations: {part-of: [index.md]}
tags: [github, integrations]
sidebar: {label: Intake, order: 1}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Intake and lists

The [receiver](../../engineering/architecture/github-webhooks/receiving.md) publishes each event to NATS, and answers GitHub without asking the database. Intake is the part of the integration service that takes the event from there.

## From an event to an entry

Intake reads the stream for external events with a position that NATS keeps, and confirms each event by itself, as [Delivery](../../engineering/architecture/events/delivery.md#readers-that-were-away) says. For each one, it does this (proposed):

1. **Find the repository** by the event's `source`, which is the address of the forge, and by the repository's ID.
2. **Write the entry,** or renew the one that's there, in one transaction.
3. **Confirm the event.**
4. **Wake the read workflow** of the integration. If the workflow misses the wake, the [wake every five minutes](../../engineering/architecture/project-management/workflows/index.md#who-starts-what) finds the entry.

The order of steps 2 and 3 matters. If the server ends between them, NATS sends the event again, and intake renews the entry once more. In the other order, a crash would lose the read.

| Situation | What intake does |
| --- | --- |
| No integration has the repository | Confirms and counts |
| The list has more than 1,000 entries, and the event is about an issue or a comment | Confirms and counts, as [Read](../../engineering/architecture/project-management/workflows/read/index.md#order-and-share) says |
| The event doesn't parse, or has an unknown kind | Confirms, counts, and logs the name of the wrong field, but not its value |
| The database doesn't answer | Doesn't confirm. It asks NATS to send the event again later, and takes no new ones meanwhile |
| The stream dropped the event before intake read it | Nothing. The comparison finds the change |

The receiver [doesn't publish events about installations](../../engineering/architecture/github-webhooks/translation.md), so the port learns of a suspended or removed one at its next call. The installation's ID in an event is only information. Calls use the installation of the integration that has the repository. An installation that the operator hasn't added has no repository in an integration, and intake drops its events that way.

## The service's own tables

The records of projects, connections, installations, integrations, repositories, and pulls belong to the model. The integration service adds these (proposed):

| Table | One row for | Unique by |
| --- | --- | --- |
| List to read | An outside record that may differ from afakt's | Repository, kind, and outside ID |
| List of changes to send | A record of afakt whose newest version isn't outside yet | Integration and record |
| Comparison | A repository: its cursor and last success, with the number of failures in a row | Repository |
| Link | An [external record](../../engineering/architecture/project-management/integrations.md#external-records) | Integration and outside ID, and also integration and record |

An entry to read also has these:

| Field | Meaning |
| --- | --- |
| Parent | The pull or issue that a review or comment is on |
| From an event | Whether the read counts toward the [share for events](../../engineering/architecture/project-management/workflows/read/index.md#order-and-share) |
| Generation | A number that grows with each renewal |
| Due | When the next try may start. Empty for an entry that's set aside |
| Failures | Count of failed tries in a row |
| Waits for | Another entry that has to go first |

**The generation keeps a renewed entry.** Read notes the number when it takes an entry, and removes the entry only if the number is still the same. A change that arrives during a read then gets a read of its own.

An entry to send has a generation too, and a mark that afakt refused an edit from outside. With that mark, Write sends afakt's version again, although it didn't change.

## Who writes what

| Data | Written by |
| --- | --- |
| Lists, comparisons, links, and marks of refused credentials | The integration service |
| Pulls, checks, reviews, work items, and questions | The work service alone. Read calls it, and the call and the removal of the entry are one transaction |
| Projects, connections, installations, integrations, and repositories | The request of whoever adds or changes them |

This way, the rules of a record have one place, whether the change comes from the forge or from a person in afakt. The [change event](../../engineering/architecture/events/delivery.md#from-a-change-to-the-stream) commits in the same transaction.
