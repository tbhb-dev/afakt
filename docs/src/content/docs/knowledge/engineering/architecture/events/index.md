---
type: Index
title: Events architecture
description: Events in afakt with their senders and readers, and the difference from telemetry or an audit record, for people and agents who build it.
status: draft
updated: "2026-12-28"
tags: [afakt, events, architecture]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Events architecture

An event is a short message about a change to a record, and it says where to find that record. With events, the web UI shows a change without asking all the time, and a push to GitHub can start work in afakt. [Today](#today) lists the parts that exist.

## The whole in five minutes

![GitHub sends a webhook to the receiver, which checks the signature and publishes an external event to the stream AFAKT_EXTERNAL_EVENTS. From there it goes to the integration service. That service reads the record at GitHub and changes afakt's own record in the database. Other parts of the server change records there too. Each change writes an outbox row in the same transaction. The outbox relay publishes these rows as change events to the stream AFAKT_EVENTS. Its readers are the web UI through the server, other servers, and parts that start work, such as an image build.](./path.d2)

- **An event says where to look, and never what's there.** The reader then reads the record itself. If an event comes twice, or late, or never, afakt loses time but still ends up with the right state.
- **The database decides, and not the stream.** A change and its event commit in one transaction, so neither exists without the other.
- **Change events are about afakt's own records.** For something outside, such as a pull request on GitHub, there are external events.
- **Each type has a record** in the [catalog](envelope.md#the-catalog), which says who sends it and who reads it.

The fields and the names are in [Event format](envelope.md). [Event delivery](delivery.md) describes the streams, and what happens when a part is gone. The [events standard](../../../../../../rules/engineering/events.yaml) has the rules for code.

## Change events and external events

| | Change event | External event |
| --- | --- | --- |
| Says | A record of afakt's own changed | Something may have changed in an outside system |
| Starts with | A commit in afakt's database | A webhook. afakt's database hasn't changed yet |
| Way into NATS | Through the outbox | Directly from the receiver |
| Who reads it | Everyone who needs to know | The integration service, and nobody else |

**The integration service** is the planned part of the server that updates afakt's records when something changes on GitHub. After an external event, it reads the record at GitHub and changes afakt's own. That change then sends a change event. The rest of afakt never depends on GitHub's messages, and it works the same way if a webhook never came.

**They have separate streams,** because anybody can comment on a public repository. Without the separation, a flood from there could push out the events that the web UI waits for.

## Readers

| Reader | Reads | Why |
| --- | --- | --- |
| The web UI, through the server | Change events | It refreshes what's on the screen. A browser never talks to NATS |
| Other servers, in hosted mode | Change events | One server has the connection to an agent, and has to notice when another one ends the launch or replaces a secret |
| Parts of the server that start work | Change events | A new commit in a repository can start the build of its workspace image |
| The integration service | External events | It brings afakt's records up to date |

**An event never replaces a check.** A server that's about to use a secret, or to accept a request from a launch, asks the database. The event only makes it look sooner.

## What isn't an event

| Record | Answers | Difference |
| --- | --- | --- |
| [Telemetry](../observability/index.md) | What happened inside afakt, and how long did it take? | It goes to the collector. No part of afakt acts on it, except for some detectors |
| Audit record | Who did what, and was it allowed? | It has the details, and afakt must not lose any. An event has none, and afakt can do without it |
| [Fault report](../fdir/reports.md) | What's wrong now? | It goes to the fault manager, which has to work without NATS |
| [Agent launch event](../../../terms/agent-launch-event.md) | Which states did this launch have? | It's a row of the launch's history in the database, and stays there |
| Session transcript | What did the agent say and do? | Each session has its own subjects in two streams that all sessions share, with the content |
| Message to a worker or a guest | What should it do? | It's a request on a connection, and gets an answer |

**An alarm doesn't depend on events either.** The list of alarms comes from the database, so stuck events can't hide one.

**No event starts a workflow that somebody waits for.** A person who starts an agent gets their answer from the request itself. Whatever starts work after an event also compares the records from time to time, in case an event never came.

## What's settled

- GitHub's webhooks become events in NATS.
- Events have a standard, a design, and a catalog.
- Audit records are separate, and have their own form.
- afakt has no code for old forms of an event.

Everything else on these pages is a proposal.

## Choices that are open

| Choice | Recommendation |
| --- | --- |
| Whether an event has the new state of its record | No. The reader would have to trust its order, and a secret or a stranger's text could get into it. Each reader reads the record once more instead |
| How long a reader can be away and still get every event | 24 hours. After that, it reads everything again |

## Order of the work

1. **External events for pull requests:** the receiver publishes them to their stream. The first reader is the integration service.
2. **Change events:** the outbox and its relay. The first type comes with its reader, such as a screen that updates by itself.
3. **Further types,** each together with a reader.

## Today

- The server starts a NATS server of its own, or connects to one. At its start, it checks the connection and sets up the stream for external events. It has no other streams. It also accepts a connection without encryption or credentials.
- The [webhook receiver](../../../../../../../../internal/adapter/inbound/webhook/github.go) checks the signature of a webhook. For each `pull_request` webhook, it publishes an external event to that stream.
- The server writes each project's change event into the [outbox](../../../terms/outbox.md) in the same transaction as the change. Those rows wait there for a relay, which doesn't exist yet.
- afakt doesn't read events or send change events yet. The [catalog](envelope.md#the-catalog) has draft records for workloads and for the records of [work management](../work-management/index.md). It also has one for the external event of a pull request.
