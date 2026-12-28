---
type: Architecture
title: The observer
description: How a program on another computer notices that the server's computer is off or can't be reached.
x-afakt-id: 01majp1y2bfy4bd5sc5n78e0sa
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-25T03:39:33Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code
      model: anthropic:claude-opus-5-6
      at: "2026-12-25T03:39:33Z"
tags: [afakt, faults, architecture]
sidebar: {label: Observer, order: 8}
x-afakt-relations:
  describes:
    - ../../../../../../systems/observer.yaml
    - ../../../../../../requirements/observer/sign-checkpoint.yaml
    - ../../../../../../requirements/observer/refuse-checkpoint.yaml
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# The observer

Nothing on the server's computer can raise an alarm when that computer is off. For this reason, `afakt-observer` runs on another one. Nobody has built it yet. Decisions exist for the program and its place, and the rest of this page is a proposal.

## How it works

1. **Every minute, the [watchdog](watchdog.md) sends a heartbeat.** It contains the time, the version, the state of the server, and the operator's [quiet hours and away mode](../alarms/delivery.md#quiet-hours-and-away-mode). It also has the number and the fingerprint of each new record in the [audit log](../audit/integrity.md#checkpoints) (proposed).
2. **If none comes for five minutes, the observer raises one alarm.** It doesn't repeat the alarm for the same outage.
3. **When the heartbeat is back, the observer says so,** and ends the alarm.

The Prometheus community knows this as a [watchdog alert](https://runbooks.prometheus-operator.dev/runbooks/general/watchdog/). That alert is always active, and a service outside raises the alarm when it stops.

**It can't tell why the heartbeat stopped.** The computer may be off, asleep, or without a network. The alarm gives the time of the last heartbeat and the state of the server at that time.

**It only listens.** Without any access to the server's computer, an observer that someone has taken over leads them no further. Each heartbeat has the watchdog's signature. Nobody else can send one.

## Audit checkpoints

For the audit log, the observer checks that it only grows (proposed). New records have numbers, and those have to go on from its last checkpoint. If they do, the observer adds their fingerprints to its [running hash](../audit/integrity.md#the-running-hash), and signs the new checkpoint. A list that the server sends twice, after a lost answer, gets the same answer twice.

It never sees the records themselves. A change to an old one only shows when somebody [checks the log](../audit/integrity.md#when-afakt-checks) against these checkpoints.

If a number doesn't fit, or an old one comes with another fingerprint, somebody has made the log again or restored an old backup. In both cases, the old checkpoint stays, and an alarm goes out. After a restore, an operator confirms it there. [Integrity of the audit log](../audit/integrity.md#checkpoints) has the steps. A plain heartbeat service on the internet can't do this part.

## Planned stops

Before a planned stop, the last heartbeat says how long it takes. The observer waits that long, and then expects the next one.

A laptop that sleeps does the same. If it can't say how long it sleeps, someone sets the times when it's expected to run.

## Its alarm

The observer sends its alarm by itself, because it can't reach the server. [Alarm delivery](../alarms/delivery.md) describes how. An agent can do little for a computer that's off, so the first version of the observer doesn't start one.

## Who watches the observer

The watchdog gets an answer to each heartbeat. If none comes for an hour, it reports `observer-silent` to the server. Then the server's computer works, and the usual alarms do too.

## Where it runs

| Setup | The observer |
| --- | --- |
| More than one computer | On any of them that isn't the server's, such as one with a worker |
| One computer | A service on the internet that expects a heartbeat does the same job |
| Kubernetes | Outside the cluster |
| `afakt` with `--local` | Isn't needed, because there's no server |

## Tests that have to pass

- When the server's computer loses its network, one alarm comes within six minutes, and it ends when the network is back.
- A planned stop doesn't raise an alarm until its time runs out.
- A heartbeat with a wrong signature doesn't count.
- When the observer ends, the server reports it.
- A heartbeat with new audit records that continue the last checkpoint gets a signature. The same one again gets the same signature.
- One with a lower audit number, with a hole, or with another fingerprint for an old number raises an alarm.
