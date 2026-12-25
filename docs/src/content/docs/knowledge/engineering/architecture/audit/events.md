---
type: Architecture
title: Audited events
description: The events that afakt records in each area, with their writers, and the number of records on a normal day.
x-afakt-id: 01mang7tc3fmbb5q8c4rwraa2k
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-25T02:24:50Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code
      model: anthropic:claude-opus-5-6
      at: "2026-12-25T02:24:50Z"
tags: [afakt, audit, architecture]
sidebar: {label: Events, order: 2}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Audited events

This page lists what gets into the audit log, area by area. It's for people and agents who build a part of afakt and want to know what it has to record. The page is a proposal, except for the two events for secrets that [exist today](index.md#today).

## What gets in, and what doesn't

**An event is on the list if one of the [questions](index.md#the-questions) needs it.** That gives four rules:

1. **Every change by somebody** to what others can do. Examples are a policy, a role, a secret, and a published port.
2. **Every use of a right** that has an effect outside afakt, such as a connection, a command, or a push to a forge.
3. **Every look at private content,** such as a workspace's files or a transcript.
4. **Every refusal,** with a [limit](#refusals) on the number of records.

These stay out:

- **Ordinary reads,** such as `list` and `view`. They show names and states. The web UI repeats them all the time, and no question needs them. Each one still says in its [specification](adding-an-event.md#statement-of-an-api-operation) that it audits nothing, and why.
- **Single model requests, tool calls, and requests inside a connection.** The [grant](../workloads/network-credentials.md#audit) or the connection has the record.
- **What afakt does alone and nobody decided,** such as a retry, a health check, or a circuit breaker that opens. If a breaker refuses a connection, the refusal says so.

## The order of record and effect

The column **Order** says what comes first. [Record and effect](writing.md#three-orders) explains the three:

| Order | Meaning |
| --- | --- |
| Together | The change and its record are one transaction |
| Record first | The record is safe on disk before the effect starts |
| Effect first | It happens in any case, and the record follows |

## By area

The server writes everything here, except where the table says supervisor.

### Secrets and credentials

| Event | When | Order | Holds |
| --- | --- | --- | --- |
| `secrets.create`, `secrets.rotate` | Somebody stores a value | Record first | Secret, type, version |
| `secrets.update` | Somebody changes the description or the date | Together | Which fields, and the old date or description |
| `secrets.delete` | Somebody deletes a secret | [Effect first](writing.md#effect-first) | Secret, and the number of grants that ended |
| `secrets.grant` | A launch, a refresh, a check, a report about usage, or a profile gets a secret | Record first | Secret, version, purpose, grant ID |
| `secrets.reveal` | A person wants to see a value | Record first | How they proved that they're there, and terminal or pipe |
| `image-tokens.create` | A pull needs a token | Record first | Image, permissions, end |
| `certificates.issue` | A worker or a supervisor gets its first certificate | Record first | SPIFFE ID, serial number, end. A renewal has no record |

### Operations of the API

| Event | When | Order | Holds |
| --- | --- | --- | --- |
| The operation's permission, such as `llm-profiles.create` | Each operation that changes something | Together, or record first | Object, changed fields, revisions |
| `workspaces.files.read`, `agent-sessions.read`, `workloads.execs.read` | Somebody looks at files, transcripts, or output | Record first | Object, and how much |
| The operation's permission, with `denied` | A refusal | Effect first | Who, what, and which rule |

Each operation [states](adding-an-event.md#statement-of-an-api-operation) which of these it writes.

### Decisions about rights

| Event | When | Order | Holds |
| --- | --- | --- | --- |
| In the event itself | Each check of a rule for something on this page | | [`decision`](record.md#the-decision) |
| `tool-calls.approve` | A person approves or refuses what an agent asked for | Together | Launch, tool, the answer, and the approval's end |

A decision has no record of its own beside the action. Otherwise, each action would be in the log twice.

### Commands in workloads

| Event | When | Order | Holds |
| --- | --- | --- | --- |
| `workloads.exec`, `workloads.debug`, `workloads.editor.start` | A command, a debug container, or an editor starts | Record first. The outcome has the exit code | Container, arguments, names of variables, a running launch |
| `workloads.execs.attach`, `workloads.execs.read` | Somebody watches or types | Record first | The command's ID, and whether they can type |
| `workloads.execs.signal` | Somebody sends a signal | Effect first | The command's ID, and the signal |
| `workspaces.files.write`, `workspaces.git.write` | Somebody changes the workspace from outside | Record first | Path, size, and kind |

What an agent runs inside its own workload isn't here. afakt can't see it reliably, because the guest would have to report it.

### Network

| Event | Writer | When | Order | Holds |
| --- | --- | --- | --- | --- |
| `network.resolve` | Supervisor | The first lookup of a name in a launch | Record first | Name and type |
| `network.connect`, `network.associate` | Supervisor | A connection or a stream of UDP packets starts | Record first. The outcome has the bytes | Name, address, port, protocol |
| `network.apply-rules` | Supervisor | New rules apply | Effect first | Both versions, and the number of connections that closed |
| `ports.publish`, `ports.share` | Server | A port opens to others | Together | Port, kind, for whom, until when |
| `ports.unpublish`, `ports.unshare` | Server | It closes again | Effect first | Port, and the reason |
| `ports.open` | Server | Somebody connects to a port | Record first. The outcome has the bytes | Port, `via`, generation |

**A name lookup counts as something that leaves the workload.** A program can put data into the name itself, and somebody's name server then gets it. The first lookup of each name is enough, because asking again sends the same name.

### Life of a workload

| Event | When | Order | Holds |
| --- | --- | --- | --- |
| `agent-launches.create` | Somebody or something asks for a launch | Together. The outcome has the result | Agent, profile, repository, who asked |
| `agent-launches.cancel` | Somebody stops it | Effect first | Launch, and the reason |
| `workloads.create`, `workloads.start`, `workloads.unpause` | A workload begins or goes on | Record first | Image digest, [security level](../workloads/security-presets.md), agent |
| `workloads.stop`, `workloads.kill`, `workloads.pause`, `workloads.delete` | It ends or stands still | Effect first | The reason |
| `workloads.violate-protocol` | The guest [breaks the rules of its connection](../workloads/vm-control-api.md#mistakes-and-attacks). Written by the supervisor | Effect first | Kind of violation, and the count |
| `workloads.block-egress`, `workloads.quarantine` | [Containment](../workloads/containment.md) begins, with an outcome for each step | Effect first | Who or what started it |
| `workloads.unblock-egress`, `workloads.lift-quarantine` | An operator ends it | Record first | The operator, and which data they looked at |

### Policy and configuration

| Event | When | Order | Holds |
| --- | --- | --- | --- |
| `policies.update` | Somebody changes a rule, a role, or an agent's profile | Together | Old and new version |
| `configuration.load` | The server starts, or reads its settings again | Effect first | Hash of the settings, and the names of those that changed since the last time |
| `audit.*` | Somebody changes how long records stay, or removes a text | Together | Old and new value |

A person can edit the server's configuration file with any editor. afakt can't record that moment, so it records what it finds when it reads the file.

### Sign-ins

| Event | When | Order | Holds |
| --- | --- | --- | --- |
| `sessions.create` | A person signs in, or fails to | Record first | Method, computer, and result |
| `sessions.delete`, `tokens.delete` | A sign-in ends, or somebody withdraws a token | Effect first | Session or token ID |
| `tokens.create`, `workers.create-grant` | Somebody makes a token, or lets a worker join | Together | For what, and until when |
| `workers.join` | A worker uses its grant | Record first | Worker, address, version |

### GitHub

Agents never act on GitHub themselves. afakt does it after a run, with its own token.

| Event | When | Order | Holds |
| --- | --- | --- | --- |
| `forge.fetch` | afakt opens the way to a private repository | Record first. The outcome has the bytes | Repository, and the grant |
| `forge.commit` | afakt signs a commit | Record first | Launch, repository, and the commit's hash |
| `forge.push` | afakt pushes | Record first | Branch, and the old and the new commit |
| `forge.open-pull-request`, `forge.comment`, `forge.review` | afakt writes on GitHub for an agent | Record first. The outcome has the number | Repository, and the kind |

GitHub has a log of its own, but only for [organizations and for 180 days](https://docs.github.com/en/organizations/keeping-your-organization-secure/managing-security-settings-for-your-organization/reviewing-the-audit-log-for-your-organization). It shows afakt's app as the actor, and never the launch.

### Updates of afakt

| Event | When | Order | Holds |
| --- | --- | --- | --- |
| `afakt.update` | A new version replaces the server's program. The new one writes the outcome | Record first | Both versions, the digest, the signature's check, and who or what asked |
| `afakt.start`, `afakt.stop` | The server starts or ends | Effect first | Version, and whether the last end was a clean one |
| `workers.update` | A worker connects with another version than last time | Effect first | Both versions |

### The audit log itself

| Event | Writer | When | Order | Holds |
| --- | --- | --- | --- | --- |
| `audit.read`, `audit.export` | Server | Somebody queries or exports | [Record first](reading.md#records-about-reading) | Filter, and the number of records |
| `audit.heads` | Server | Once a minute, if supervisors sent records | | The latest hash of each [chain](integrity.md#the-chain) |
| `audit.expire`, `audit.redact` | Server | Records go because of their age, or a text goes | Together | Which ones |
| `audit.gap` | Both | The writer couldn't write a record | Effect first | Start, end, number, and reason |
| `audit.close` | Supervisor | Its chain ends | | The reason |

## Refusals

A program can try the same forbidden address 64 times a second, all day. One record each would be 5.5 million (64 × 86,400), and would fill the disk that everyone shares.

- **The first refusal gets a record at once.**
- **The same one again only counts.** Same means the same actor, object, and rule. Once a minute, one record has the count.
- **At most 100 different ones a minute get their own record** for each actor. After that, one record has the number of the rest.

## A normal day

These numbers are assumptions about one operator, with 100 launches a day of half an hour each, and each in a workload of its own. Nobody has measured a real day.

**One launch:**

| What | Records |
| --- | --- |
| The launch: request and outcome | 2 |
| The workload: create and delete, with an outcome each | 4 |
| One certificate, and one grant for the model | 2 |
| GitHub: fetch, push, and pull request with an outcome each, and one commit | 7 |
| **Without the network** | **15** |
| 30 names, looked up for the first time | 30 |
| 60 connections, with an outcome each | 120 |
| 5 refusals | 5 |
| **Network** | **155** |

**Everything else in a day:**

| What | Records |
| --- | --- |
| Commands by people: 50, with an outcome each | 100 |
| Changes through the API | 150 |
| Looks at files, transcripts, and output | 200 |
| Refreshes of two sign-ins, 24 each, with an outcome each | 96 |
| Connections to previews: 150, with an outcome each | 300 |
| Updates: 5 of the server with 4 records each, and 5 on each of 3 workers with one | 35 |
| Sign-ins, policies, settings, and queries of the log | 50 |
| `audit.heads`, at most once a minute | 1,440 |
| **Sum** | **2,371** |

**Together:**

| | Calculation | Records a day |
| --- | --- | --- |
| Network of workloads | 100 × 155 | 15,500 |
| Launches | 100 × 15 | 1,500 |
| Everything else | | 2,371 |
| **Sum** | | **19,371** |

Four of five records are about the network. [Storage](storage.md#growth) turns this into gigabytes.

## Open questions

- **Does afakt record every permitted connection of a workload?** Recommendation: yes. "What left this workload?" is the question that people ask after a break-in, and no other source answers it. The cheaper choice is one record for each destination and launch, with sums. It makes fewer records, and loses the times and the addresses.
- **Which events get a record for looking at content?** Recommendation: files, transcripts, and output of commands. A log line of afakt itself isn't private content.
