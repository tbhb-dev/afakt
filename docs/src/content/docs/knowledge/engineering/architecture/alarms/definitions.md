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

The record is a YAML file in `docs/src/alarms/`. Like every record, it has a type, an ID, and a status. `docs/cue/alarm.cue` has the exact rules, and `//docs:records_test` checks them.

| Field | Says |
| --- | --- |
| `title` | What's wrong, in at most 60 characters. A text message starts with it. |
| `description` | The condition in a sentence or two |
| `x-afakt-alarm-level` | `now` or `today` |
| `x-afakt-alarm-affects-users` | `true` if users of a product have trouble whenever this alarm is open. It then opens an incident at once (proposed). With `false`, the agent that answers opens one if users have trouble. |
| `x-afakt-alarm-needs-person` | Why only a person can end it, such as with a new sign-in. The operator then hears about it at the same moment as the agent. The field is optional. |
| `x-afakt-alarm-raised-by` | Which program raises it: `server`, `watchdog`, or `observer` |
| `x-afakt-alarm-ends-when` | What a check has to find before the alarm ends |
| `x-afakt-consequence` | What happens if nobody acts |
| `x-afakt-code` | Where the code raises it. Without this field, nothing raises it yet. |
| `detects` | Which [faults](../fdir/responses.md#the-fault-catalog) can lead to it. An alarm without a fault page gives the reason in `x-afakt-alarm-without-fault`. |
| `handled-by` | Which procedure says what to do |

**A draft doesn't need its procedure yet,** so a design can bring its alarms before anybody has written what to do. An approved alarm needs one.

**Some settings are still missing,** because nothing would read them yet. Whoever builds the part that needs one adds its field:

- the time that the fault manager has for repairs before the alarm
- the time and the number of tries that an agent has
- the actions that an agent may take without asking

The proposal is one value for each level. An alarm needs a reason for a value of its own.

## The procedure

The procedure is a page in [fault management](../../../processes/fault-management/index.md). Alarms with the same procedure share one page. It has the same five sections as any other procedure:

1. **When to use it.** This says what's wrong, and what happens if nobody acts. Nobody needs an alarm without an answer to the second question.
2. **What you need,** such as access to a computer.
3. **Steps,** starting with how to confirm the alarm. If a fault page already has the steps, the procedure links to them. Once the fault manager has recovery actions, this section lists them, so nobody repeats what it already tried.
4. **Done when.** This is what somebody else can check.
5. **When to stop and ask.** An agent needs to know what it can't decide.

## An example

```yaml
type: Alarm
title: A computer's disk is almost full
description: The disk with the workloads has so little space left that afakt refuses new ones there.
x-afakt-id: 01mayftj73e14tnxgcty9t524f
x-afakt-alarm-status: draft
x-afakt-alarm-level: today
x-afakt-alarm-affects-users: false
x-afakt-alarm-raised-by: server
x-afakt-alarm-ends-when: the computer has enough free space for a new workload again
x-afakt-consequence: No workload starts on that computer. If the disk fills up, running workloads can lose files.
x-afakt-relations:
  detects:
    - "../content/docs/knowledge/engineering/faults/mac-disk-full.md"
  handled-by:
    - "../content/docs/knowledge/processes/fault-management/alarms/free-disk-space.md"
```

## Which faults get an alarm

Most don't, and [each of those has a reason](faults-without-alarm.md). A fault gets one under three conditions:

- **Nobody would notice in time.** Whoever ran a command sees its error, and doesn't need an alarm too.
- **It doesn't end by itself.** A usage limit starts over at a known time, and a provider comes back without anyone's help.
- **Somebody can do something about it,** and waiting makes it worse or stops more work.

**Faults with the same first step share one alarm.** Its procedure tells them apart.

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

- Every alarm that the code raises has an approved record.
- Each fault and each procedure in a record exists. `//docs:records_test` checks this today.
- Each alarm has a test that causes its fault.
