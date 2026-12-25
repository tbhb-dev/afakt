---
type: Index
title: Audit log architecture
description: What afakt's audit log answers, what an audit record is, and which parts exist, for people and agents who build it.
status: draft
updated: "2026-12-25"
tags: [afakt, audit, architecture]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Audit log architecture

The audit log says who did what in afakt, on whose authority, and whether a rule allowed it. One person runs afakt here, on more than one computer, and its agents work alone. Nobody watches them while they do. Afterward, the log tells that person what happened.

**These pages describe the finished design, and nearly everything here is a proposal.** [Today](#today) says what's on `main`. [What's settled](#whats-settled) lists the points with a decision.

## The questions

Everything in this design has to help answer one of these. What helps with none of them stays out.

| Question | Example |
| --- | --- |
| Which agent did this, and who had it started? | A commit looks wrong. Which launch made it, and which person or program asked for that launch? |
| Which credential did it use? | A key leaked. Which launches had it since May? |
| Was it allowed, and which rule decided? | A connection failed. Which row of the rules refused it? |
| What left a workload, and for where? | A site turns out to be hostile. Which workloads connected to it, and how much did they send? |
| What changed a policy, a role, a setting, or afakt itself? | Agents can publish ports now. Since when, and who changed that? |
| Is anything missing or changed? | An agent may have tried to hide something. Would anybody notice? |

[Reading the log](reading.md#the-questions-as-commands) has a command for each of them.

## The whole in five minutes

![People, agents, and workers send requests to afakt server, which writes audit records into its database, together with the change or before the effect. On each worker's computer, the supervisor of a workload writes records to a file of its own first. It signs them and sends them to the server through the workload proxy, which writes none itself, like the guest. The server sends back a signed receipt. Once a minute, the server gives the latest hash to the watchdog, which sends it to the observer on another computer. Telemetry gets a copy of each record.](./overview.d2)

- **An audit record is one line of JSON** with an actor, an action, an object, and a decision. [The record](record.md) has the fields.
- **Only two programs write records:** `afakt server` and the [supervisor](../workloads/supervision.md) of a workload. Both are outside the workload. What the guest says about itself is in a separate field, marked as a claim.
- **Whatever gives someone something waits for its record,** such as a secret, a command, or a connection. Without the record, afakt refuses.
- **Whatever takes something away never waits.** A stop, a refusal, or a quarantine happens first. [Record and effect](writing.md) has the list.
- **Each record has the hash of the one before it.** Once a minute, the latest hash goes to the [observer](../fdir/observer.md) on another computer. After that, nobody on the server's computer can change the past unnoticed. [Integrity](integrity.md) says against whom that helps, and against whom it doesn't.
- **The records are in the server's database.** Connections stay for 90 days, and everything else for a year (proposed). [Storage](storage.md) has the sizes.

| Page | Answers |
| --- | --- |
| [The record](record.md) | Which fields it has, who the actor is, and what never gets in |
| [Audited events](events.md) | The events in each area, and the number of records on a normal day |
| [Record and effect](writing.md) | What comes first, what happens without a record, and how records get to the server |
| [Integrity](integrity.md) | How somebody notices a missing or changed record |
| [Storage](storage.md) | Tables, retention, growth, backup, and restore |
| [Reading the log](reading.md) | Commands, API, permissions, export, and the web UI |
| [Adding an event](adding-an-event.md) | What a new part of afakt has to do, and the tests for it |

## Definition of an audit record

**An audit record says that somebody decided or did something that changes what others can do, know, or trust.** It needs an actor and a decision. If nobody asked and nobody decided, it's something else:

| Kind | Answers | Why it isn't the audit log |
| --- | --- | --- |
| [Logs, traces, and metrics](../observability/index.md) | What happened inside, and how long did it take? | They may lose data, and afakt keeps them for days. Anything in a workload can send them |
| [Fault report](../fdir/reports.md) | What's broken now? | It describes a condition. No one did it on purpose |
| History of a workflow in Temporal | Which step is it at? | It keeps a workflow going. Temporal [deletes it](https://docs.temporal.io/temporal-service/temporal-server#retention-period) some time after the workflow ends, by default after three days, and it doesn't know who asked |
| History of a state, such as a launch's | When did it change from one state to the next? | It has every change, also those that nobody decided. The audit log has the request and the end |
| Model requests and tool calls | What did one launch send to a model or a tool? | They have tables of their own, with one row each. Each row has the ID of the [grant](../secrets/access.md#grants) that it used |
| Session transcript | What did the agent say? | It's content. The audit log never has any |

The trace ID connects them. An audit record leads to the logs of the same request, as long as those exist.

**The copy goes one way.** After a record is in the database, telemetry gets a copy for dashboards. If the two differ, the database is right.

**With `--local`, there's no audit log.** The person, their programs, and the workload's folder all belong to one user, so a log there wouldn't prove anything. The supervisor writes an event log into the folder with the same lines, so that people can look something up. A `delete` of the workload removes it. A local agent's use of a model goes through the server, which records the grant.

## What's settled

- Each grant of a credential has one audit record. A model request points to the record of its grant.
- Each operation of the API states what it audits. That includes operations that only read. See tbhb-dev/afakt#308.
- An [audit record](../observability/index.md#kinds-of-records) never exists as telemetry only.
- No secret, prompt, or body is ever in a record.

Everything else is a proposal.

## Open decisions

| Decision | Recommendation | What it changes |
| --- | --- | --- |
| [How long does afakt keep records?](storage.md#how-long-records-stay) | 90 days for connections of workloads, a year for everything else | 4.8 GB with 100 launches a day. A year for all is 12 GB |
| [Does the latest hash leave afakt?](integrity.md#place-of-the-checkpoints) | Only to the observer, on a second computer of the same operator | Without it, a program with the server's user can rewrite the log unnoticed |
| [Which actions fail without a record?](writing.md#three-orders) | Whatever gives access or shows private content. Never a stop or a refusal, and not the operator's own look at the log | A full disk stops new work, but never a stop |
| [Does a connection wait for the disk?](writing.md#cost-of-a-sync) | Yes, after a measurement on a Mac | About 6 ms for each connection on a Linux server |
| [Does each permitted connection have a record?](events.md#open-questions) | Yes | Four of five records are about the network |
| [Are a command's arguments in the log?](record.md#open-questions) | Yes, up to 2 KiB | Somebody can type a password there |
| [May an agent read the log?](reading.md#who-may-read) | Not by default | An agent that answers alarms needs a right in its profile |

## Today

- **There's one table, `secret_audit_events`.** `internal/app/secrets` writes two events: `created` for a new secret, and `granted` when the LLM gateway gets one. The code in `internal/app/llmprofiles` asks for the second.
- **The entry comes first.** If the server can't write it, the action fails with `audit-unavailable`.
- **The table only grows.** Triggers in both databases refuse to change or delete an entry.
- **Nobody can read it yet,** except with a database tool. The code has a function for it that no command or route uses.
- **The entries have no link to each other.** Somebody who can write to the database file can remove one, and nobody would know.
- **No other part of afakt writes an audit entry.** The pages on workloads, network, and commands describe theirs as plans.
- **After a power failure, the latest entry can be missing.** With the current settings, SQLite [doesn't promise more](https://www.sqlite.org/pragma.html#pragma_synchronous). [Storage](storage.md#one-database) has the settings that fix it.

The [tables in this design](storage.md#tables) replace `secret_audit_events`, without its old entries.
