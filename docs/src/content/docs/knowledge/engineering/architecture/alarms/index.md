---
type: Index
title: Alarm management
description: What counts as an alarm in afakt, who gets it, how soon, and what happens until someone acts.
status: draft
updated: "2026-12-23"
tags: [afakt, faults, architecture]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Alarm management

An alarm is a request for help with something that afakt couldn't fix by itself. These pages say when there is one, who gets it, and how it reaches them. The [fault manager](../fdir/index.md) raises most alarms. Nobody has built any of this yet. [What's settled](#whats-settled) separates decisions from proposals.

## Definition of an alarm

**Something is wrong, afakt couldn't fix it, and somebody has to act in time.** If one of the three is missing, it's something else:

| What happened | Kind | Where it shows |
| --- | --- | --- |
| A workload lost its connection, and got it back | A fault that afakt fixed | The history |
| A launch waits for a free computer | A normal state | The launch |
| Someone has to approve a merge | A decision | [The list of what waits for them](../work-management/waiting.md#the-list-for-one-person) |
| The disk is full, and cleaning up didn't help | An alarm | Below |

Google's rule for its own on-call engineers is [close to this](https://sre.google/sre-book/monitoring-distributed-systems/): a page has to be urgent, and has to need a person who thinks. afakt has one more step on the way, because an agent thinks first.

## Levels

A level says how soon someone has to act, and not how bad something sounds.

| Level | Who gets it | Example |
| --- | --- | --- |
| **Now** | An agent and the operator, at the same moment | A credential may be in the wrong hands |
| **Today** | An agent. The operator hears about it if the agent can't finish in time. | A worker's disk is full, and other workers have room |
| **Summary** | Nobody has to act, so it isn't an alarm. The operator sees it the next time they look. | An agent fixed something, or an alarm ended by itself |

**These are always `now`:**

1. A credential may have leaked.
2. afakt couldn't contain a workload.
3. The alarm system itself doesn't work, or has stopped sending.
4. Someone changed permissions or alarm definitions without a review.
5. The agent that should answer is the suspect.

In the last case, a different agent answers, if possible from another provider (proposed). For all five, an agent may contain the damage and collect evidence, but only the operator closes the alarm (proposed).

## From a fault to an alarm

1. **Repair comes first, with a time limit.** The fault manager tries its [recovery actions](../fdir/recovery.md). The limit matters, because a repair that hangs would otherwise hide the fault.
2. **Protection doesn't wait.** If something is causing damage right now, or it's about security, afakt contains it and raises the alarm at the same moment. An [investigation of the Buncefield fire](https://www.icheme.org/media/10706/buncefield-report.pdf) gives the reason. The gauge got stuck, so the alarms that relied on it never sounded. The separate switch that should have shut the valves didn't work either.
3. **One cause leads to one alarm.** The fault manager [finds what a group of faults has in common](../fdir/responses.md#finding-a-common-cause). Its alarm lists the others.
4. **The agent gets the alarm** with its procedure, the reports, and the actions that it may take.
5. **The operator gets it too** if the level is `now`, or if the agent hands over.

## Handover conditions

The server decides from facts when an agent hands over, and how sure the agent feels doesn't count, because an agent can be sure and wrong.

- Its time is up.
- It needs an action that it isn't allowed to take.
- It has used up its tries.
- It says that it's done, but the [detector](../fdir/detectors.md) still finds the fault.
- It gives up, and says why.

**No agent starts for an alarm that already has one.** When the same alarm comes back, the same record opens again, with what the last agent tried.

## The life of an alarm

| State | Means |
| --- | --- |
| Open | The condition is there. Someone has it, or it waits for someone. |
| Acknowledged | The operator has seen it. It doesn't notify them again unless it gets worse. |
| Shelved | It's still open, but doesn't notify the operator [until a set time](delivery.md#shelving). |
| Ended | A check has found that the condition is over. |
| Closed | Nobody has to do anything about it anymore. |

**An ended alarm closes by itself,** except for the five above. Those stay until the operator has looked at them, because a security problem that stops may only have become invisible.

**The levels and the states don't affect each other.** A shelved alarm keeps its level.

## While the server is down

The [watchdog](../fdir/watchdog.md) raises an alarm of its own, and starts an agent. If the whole computer is down, the [observer](../fdir/observer.md) raises the alarm from another one. Both send it to the operator [without the server](delivery.md#who-sends).

**In [safe mode](../fdir/responses.md#safe-mode), or without its database, its audit log, or Temporal, the server can't start an agent.** The alarm then goes only to the operator (proposed). The server can still send it, because it also has the open alarms in memory and doesn't use Temporal for them. Later, the watchdog could also start an agent at the server's request.

**Every alarm that was open before remains open.** Once the server is back, it reads them from the database and checks each condition again.

## What's settled

- Agents get an alarm before the operator, except for `now`. Then both get it at the same moment.
- The levels are now, today, and summary.
- The level is always `now` in the five cases.
- Repair comes first.
- The operator can shelve an alarm. Quiet hours and an away mode shelve alarms automatically, and never change their level.
- No alarm wakes the operator at night, whatever its level. They chose this knowing [its price](delivery.md#quiet-hours-and-away-mode).
- Alarms arrive as text messages and phone calls for now. Later, an iOS app takes the place of the text messages.
- [Alarm definitions](definitions.md) are YAML records in this repository. Each one links to a page with its procedure.

Everything else on these pages is a proposal.

## Choices that are open

| Choice | Recommendation |
| --- | --- |
| Which service sends text messages and makes calls | A free plan that does both, if a test shows that it's reliable. Otherwise a paid provider with self-written code. |
| What the first version leaves out | The trial period, the limit for each hour, and the monthly questions, until there are enough alarms for them to matter |
| Which other alarms are `now` | None until one of them turns out to be urgent |

## Today

afakt doesn't raise alarms yet. Their [definitions](definitions.md) come first. Failures show in logs, in `GET /readyz`, and in the output of the command that failed.

The [design system](/knowledge/design/patterns/alarms/) has displays for the two levels and the five states. No screen shows real alarms yet.
