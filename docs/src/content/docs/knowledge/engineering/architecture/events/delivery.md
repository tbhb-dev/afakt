---
type: Architecture
title: Event delivery
description: The way of a change or a webhook into NATS, the streams there, and what readers do about order, repeats, gaps, and outages.
x-afakt-id: 01mayjn6qef0rt6fh6spb4c3kq
x-afakt-architecture-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-28T15:20:00Z"
tags: [afakt, events, architecture]
sidebar: {label: Delivery, order: 2}
x-afakt-paths:
  - internal/adapter/outbound/nats/bus.go
  - internal/adapter/outbound/nats/external.go
  - internal/adapter/outbound/nats/streams.go
  - internal/platform/events/
  - internal/modules/github/internal/adapters/nats/
x-afakt-relations:
  describes:
    - "../../../../../../requirements/server/event-for-each-change.yaml"
    - "../../../../../../requirements/server/events-after-outage.yaml"
    - "../../../../../../requirements/server/reader-was-away.yaml"
    - "../../../../../../requirements/server/event-for-allowed-reader.yaml"
    - "../../../../../../requirements/server/nats-connection-protected.yaml"
    - "../../../../../../requirements/server/service-comes-back.yaml"
    - "../../../../../../constraints/nats-confirms-before-disk.yaml"
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Event delivery

This page is for people and agents who build the outbox, the relay, or a reader. It describes a proposal. Today the server creates the stream for external events at its start, and the webhook receiver publishes the events of pull requests to it. afakt has no reader for them yet.

## From a change to the stream

1. **The change and its event commit together.** The same transaction changes the record and adds a row to the [outbox](../../../terms/outbox.md), a table with the finished event. A crash can't separate the two.
2. **The [relay](../../../terms/outbox-relay.md) reads the rows that it hasn't published yet,** at most 500 at once. It's one Temporal workflow with a fixed ID, so there's never a second one.
3. **It publishes each row,** with the row's ID as the ID of the NATS message.
4. **It marks the row as published** once NATS has confirmed the message. If one row fails, the relay still goes on with the others.

**Only the relay publishes change events.** Code that published one directly after its commit could crash before the publishing, and no reader would hear about the change.

**The relay looks for unpublished rows, and never for rows after the last one.** In PostgreSQL, a transaction can commit later than one that started after it. A relay that only remembered its position would never publish that row.

## From outside

A webhook has no change in afakt's database yet, so it doesn't use the outbox. The receiver checks the signature and publishes the external event. As soon as NATS has confirmed it, the receiver answers. It never asks the database. GitHub gives up on a delivery after ten seconds, so a slow database would cost deliveries.

**The integration service finds the project,** because it has the table that says which repository belongs to which project. If no project has the repository, it only confirms and counts the event. That's normal, because an organization's webhook delivers the events of all its repositories.

## Streams

| | `AFAKT_EVENTS` | `AFAKT_EXTERNAL_EVENTS` |
| --- | --- | --- |
| Subjects | `afakt.events.>` | `afakt.external.>` |
| Keeps an event for | 24 hours | 3 days |
| At most | 256 MiB | 64 MiB |
| Largest message: 8 KiB for the event, and the rest for NATS headers | 9 KiB | 9 KiB |
| When it's full | The oldest event goes | The oldest event goes |
| Drops a repeat within | 2 minutes | 2 minutes |
| Copies in hosted mode | 3 | 3 |

**Three days for external events** is as long as GitHub can send a delivery again.

**The oldest event goes, instead of refusing a new one,** because each loss is one that readers can make up for. A stream that refused new events would hold up the relay until somebody stepped in.

**A flood in one stream doesn't remove anything from the other.** In a trial with the built-in NATS, tens of thousands of external events arrived each second. Every change event still reached its reader. Publishing one took longer, up to half a second. The server also needed much more memory, so the receiver has to limit the rate at which it accepts webhooks.

**The relay deletes published rows from the outbox after 24 hours,** and never one that isn't published.

## Order and repeats

**Events can arrive in the wrong order, and more than once.** NATS drops a repeat only if it comes within two minutes. A reader copes with both in the same way:

- **It compares the revision** with the one of the record that it last read, and ignores an event that isn't newer.
- **It reads the record** before it acts, and keeps the revision from there. If it kept the number from the event, a false one could hide every later change.
- **It asks for the record after `deleted` too.** Only the server's answer that the record doesn't exist counts, and not an error or a timeout.
- **What it does can happen twice** without harm. If it starts a workflow, the workflow's ID comes from the record and its revision or commit, so a second start does nothing.

## Readers that were away

| Reader | How it reads | When it comes back |
| --- | --- | --- |
| The web UI, through the server | From a position that the server gives with each event | It sends its last position. If the stream still has everything after it, the server goes on from there. Otherwise, the server says `reset`, and the browser loads everything again |
| Another server | From now on, without confirming | It listens again, and then reads whatever it holds in memory |
| The integration service, and parts that start work | With a position that NATS keeps, confirming each event | NATS goes on with the first event that it hasn't confirmed |

**The position comes before the loading.** For a new page, and with each `reset`, the server first gives the newest position in the stream. The browser then loads its records, and asks for all events after that position. In the other order, it would miss a change during the loading.

**In embedded mode, every start of the server leads to a `reset`.** The built-in NATS [syncs each message to disk before it confirms it](../../../../../../constraints/nats-confirms-before-disk.yaml). The position still includes the run of the server that it's from, so a browser with a position from an earlier run loads everything again, even if the stream has all the events it missed.

## Access

**Only afakt's servers connect to NATS.** Workers, workloads, and clients never do.

- **The built-in one** doesn't open a port. Only the server's user can read its files (proposed).
- **For one outside,** afakt requires an encrypted connection and credentials (proposed). If one of them is missing, the server doesn't start, unless NATS runs on the same computer. Its account there has rights only for afakt's own subjects and streams.

**A client gets only events about records that it may read (proposed).** Even without content, an event says that a record exists and when it changes.

- **The server checks each event right before it sends it,** in the same way as a request for the record. A client can listen for hours, and lose its rights in that time.
- **After `deleted`,** there's no record to check. The server then uses the project and the kind from the event.
- **The web UI doesn't get events until it has a sign-in.** Anybody who opens it could otherwise see which workloads exist.

**Each server can read and publish everything.** Somebody who has broken into one could send false events. The others then read a record without need. Apart from that, they don't rely on anything in the event.

## When something is gone

| What's gone | What happens |
| --- | --- |
| NATS | Changes still commit, and their rows wait. The relay publishes them all once NATS is back, even after days. GitHub gets an error from the webhook receiver |
| The database | Nothing can change, so there are no change events. External events still arrive, and wait in their stream |
| Temporal | The relay doesn't run, and the rows wait |
| The server, after the commit | The row is there, and the relay publishes it after the restart |
| The server, before it marks a published row | The relay publishes the row again. NATS drops the repeat, or the readers ignore it |
| The power, in embedded mode | External events that NATS hasn't confirmed yet can be missing. The integration service finds what changed when it next compares its records with GitHub |
| The oldest events, in a flood | The integration service finds those changes in the same way. A browser gets a `reset` |

**The server never stops trying to reach NATS.** At the moment, it [gives up after about two minutes](../../faults/nats-down.md).

**An alarm goes off** when a row has waited for more than five minutes (proposed).

## Embedded and hosted mode

| | Embedded | Hosted |
| --- | --- | --- |
| NATS | Part of the server, with its files beside the database | A cluster of its own |
| Servers | One | More than one. Each one reads all change events |
| Relay | One | One for all servers |
| After a power cut | Events that NATS hasn't confirmed yet can be missing | They're missing only if two of the cluster's computers fail at once |
