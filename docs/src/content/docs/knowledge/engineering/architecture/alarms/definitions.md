---
type: Architecture
title: Alarm definitions
description: What the record and the procedure of each alarm say, how a new alarm is tried out, and how afakt finds out if its alarms are any good.
x-afakt-id: 01majq61pvftrbq18fwbgy46rk
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T00:28:28Z"
tags: [afakt, faults, architecture]
sidebar: {label: Definitions, order: 2}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Alarm definitions

Each alarm has a record in this repository, and a page with its procedure. The server reads the record to raise the alarm. The agent and the operator read the page to know what to do. Changing either needs a pull request, like any other change. An agent that answers alarms can't merge such a change.

## The record

The record is a YAML file. Like every record, it has a type, an ID, and a title. The other fields are a proposal:

| Field | Says |
| --- | --- |
| `level` | Now or today |
| `faults` | Which [faults](../fdir/responses.md#the-fault-catalog) can lead to it |
| `after` | How long the fault manager may try to repair it first. Zero means at once. |
| `agent-time` | How long the agent has before the operator hears about it |
| `agent-tries` | How often the agent may try |
| `actions` | What the agent may do without asking |
| `ends-when` | Which check shows that the condition is over |
| `procedure` | Which page says what to do |

## The procedure

The procedure is a page in the knowledge base, next to the [fault pages](/knowledge/engineering/faults/). Alarms with the same procedure share one page. It has these parts:

1. **What's wrong, and what happens if nobody acts.** Nobody needs an alarm without an answer to the second question.
2. **What to do,** step by step, starting with how to confirm it.
3. **Which recovery actions the fault manager has,** so nobody repeats what it already tried. The alarm itself says which ones ran.

## An example

```yaml
type: Alarm
x-afakt-id: 01ma5t0c5ze1hr1n5ga6m2d8yk
title: A worker's disk is full
level: today
faults: [mac-disk-full]
after: 15m
agent-time: 2h
agent-tries: 3
actions: [delete-unused-images, pause-worker]
ends-when: mac-disk-full
procedure: free-disk-space
```

## Alarm overload

An excess of alarms is as bad as none, because people stop reading them. The British safety authority says so [about control rooms](https://www.hse.gov.uk/PuBns/chis6.pdf), and it's no different for one person with a phone.

- **A condition has to last** before it's a fault. The [detector](../fdir/detectors.md) counts that.
- **Each cause gets one alarm,** which also covers what follows from it.
- **An alarm that comes back within an hour is the same one** (proposed). It opens again, and doesn't start from the beginning.
- **At most three alarms notify the operator in an hour** (proposed). After that, there's one message with the number of the others. The list keeps them all.
- **This limit doesn't count the five cases that are always `now`.**

## Trying out a new alarm

A new alarm doesn't notify anyone at first. It writes to the history when it would have. Someone switches it on after these have happened:

- A test caused the fault, and the alarm came.
- An agent followed the procedure, and the fault disappeared.
- The history doesn't show an alarm without a reason.

An alarm for one of the five cases starts right away, because a false one does less harm there than a missing one.

## Are they any good?

Once a month, the summary answers these questions for each alarm:

| Question | If the answer is bad |
| --- | --- |
| Did the operator have to do something? | Lower the level, or let an agent do it |
| Did an agent fix it in the same way each time? | Make that a [recovery action](../fdir/recovery.md) |
| Did somebody find a problem before the alarm did? | Add a detector |
| Did it come at all? | Cause the fault in a test. Don't delete an alarm only because it's quiet. |

**How well agents do this is an open question.** In [one benchmark](https://arxiv.org/pdf/2607.28545) with older models, the best agent found the cause in 25% of realistic cases. For that reason, facts decide when an agent hands over, and the summary shows how often it had to.

## Checks

- Every alarm that the code raises has a record, and the code can raise every alarm that has one.
- Each fault in a record is in the catalog, and each action and procedure exists.
- Each alarm has a test that causes its fault.
