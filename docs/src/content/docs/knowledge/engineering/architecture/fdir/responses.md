---
type: Architecture
title: Responses to faults
description: How the fault manager finds a common cause and stops new work that a fault would affect. Also how it puts the server in safe mode.
x-afakt-id: 01maj5xj14f3cvvmg67s13221f
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T16:41:57Z"
tags: [afakt, faults, architecture]
sidebar: {label: Responses, order: 6}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Responses to faults

<!-- cspell:words AUTOSAR -->

The [fault manager](index.md) first tries to have the fault fixed. [Automatic recovery](recovery.md) has a page of its own. This page has the rest. It covers how the fault manager finds the cause and how it stops new work while a fault lasts. It also covers safe mode.

Limits and quarantine for a workload that causes trouble are [containment](../workloads/containment.md). They belong to the workloads subsystem, which reports them like any other fault.

## Functions

A function is something that afakt does for others, such as `create-workload`. Each belongs to one subsystem, and lists the functions that it needs. The first ones (proposed):

| Function | Subsystem | Needs |
| --- | --- | --- |
| `store-records` | Database | |
| `use-secret` | Secrets | `store-records` |
| `create-workload` | Workloads | `store-records` |
| `call-model` | LLM gateway | `use-secret` |
| `launch-agent` | Launches | `create-workload`, `call-model` |

## Restrictions

A restriction on a function means that its subsystem doesn't start new work of that kind. Each restriction applies either to one subject (such as a worker) or to the whole server.

**The subsystem asks before it starts something,** and gets a permit. Without one, the code that starts work doesn't compile, and an empty one counts as none. It's for one function on one computer, and ends after a short time. The fault manager doesn't reach into other subsystems. It answers from memory, so asking takes no time. Cars do the same. In [AUTOSAR](https://www.autosar.org/fileadmin/standards/R22-11/CP/AUTOSAR_SWS_FunctionInhibitionManager.pdf), permission for a function comes from the Function Inhibition Manager. Until that manager has started, a function that asks gets an error (7.2.2). There, each function has to remember to ask.

| When a restriction applies | Example |
| --- | --- |
| While one that it needs is unavailable | Without the database, `launch-agent` has a restriction, because `create-workload` has one |
| While a fault is active whose page says so | [Short memory](../../faults/mac-memory-short.md) restricts `create-workload` on that Mac |
| While that fault is the probable cause of others | The [example](index.md#an-example) |
| In [safe mode](#safe-mode) | All functions that start new work |

**The refusal has the name of the fault,** and says what happens next:

```text
error: function-restricted: afakt isn't starting workloads on this Mac, because it may be short of memory. They start again when that's over. Details: mac-memory-short
```

A caller that can wait, such as a workflow, asks again later. That's not another try, so it doesn't count toward a limit.

**It ends by itself** when the fault ends. If the same one comes back three times in an hour, it stays until an agent or a person ends it (proposed), the same way as when [recovery stops](recovery.md#when-it-stops). Otherwise afakt would go back and forth without anyone noticing.

## Finding a common cause

The [fault catalog](#the-fault-catalog) says what each fault [can cause](../../guides/relations.md). The fault manager follows these links backward from the reported faults.

1. **It waits 10 seconds (proposed)** after a new report, because a symptom often arrives before its cause. A restriction for an unavailable function doesn't wait.
2. **If a reported fault can cause others that came after it or a short time before,** those are its symptoms. They stay in the history, but don't get an alarm or a response of their own.
3. **Take a fault that nobody reported.** If it can cause at least three of them on the same subject or on one computer within 5 minutes (proposed), it's the probable cause.
4. **If more than one could be the cause,** the fault manager doesn't pick one. The alarm lists them all.
5. **Without a link,** the fault manager handles each fault alone. When triage finds a link that was missing, it goes on the fault page.

Step 2 follows the AUTOSAR [Diagnostic Event Manager](https://www.autosar.org/fileadmin/standards/R22-11/CP/AUTOSAR_SWS_DiagnosticEventManager.pdf). There, a failure counts as a consequence while a part that it depends on has failed, and a delay leaves time for the cause to arrive (7.3.6).

**A check of a probable cause comes before anything else.** If the result from its detector is unknown, the only permitted actions are ones that don't interrupt anything. [Recovery](recovery.md#if-the-cause-is-only-probable) has the details.

**If a symptom outlasts its cause, the fault manager handles it as a fault of its own.** The fault manager had hidden it and not solved it.

## Safe mode

Safe mode is one switch for the whole server. It's for a fault that makes afakt itself unreliable, when nobody can say which functions still work.

| In safe mode | |
| --- | --- |
| Stops | New workloads, agent launches, merges, attempts of changes, publications, scheduled work, and work that a webhook would start. Recovery actions too, because they may act on wrong data (proposed) |
| Goes on | Running workloads and agents with the secrets and models that they already use |
| Works | Looking at everything, stopping and deleting it, alarms, and reports |

**The operator can stop everything at once** (proposed). One command starts safe mode, takes queued pulls out of the merge queue, and then ends every launch and workload within 15 seconds. Their files stay. An attempt of a change takes no step after the one that's under way. Its [state](../change-management/changes.md#attempts) then follows from its results and checks: `succeeded` if that was the last step and every check passes, and `halfway` if a target is neither as before nor as wanted. Withdrawals of releases still work. The LLM gateway refuses every launch at once, also one on a computer that doesn't answer. If the command couldn't stop something, it fails and names it, such as each such workload with its computer, or a queued pull while the forge is down. afakt tries again until it has ended. Because safe mode already holds everything back, nobody has to clear a [pause](../work-management/waiting.md#pauses) on each piece of work afterward, unless they set one themselves. When the operator ends safe mode, afakt lists what the stop has ended, and they choose what stays paused.

**What starts it:**

- **A fault that's marked for it in the [catalog](#the-fault-catalog).** The first two would be a [damaged database file](../../faults/database-file-damaged.md) and [another program's database](../../faults/wrong-database.md), if the server notices it while it runs. At the start, the server refuses to run instead.
- **A person or an agent,** with a command.
- **Doubt.** If the server can't read whether it had been in safe mode, it's in safe mode.

**Only a person ends it.** The server checks first that the fault is over, and shows what's still active. In spacecraft too, [recovery is up to the ground](https://ecss.nl/wp-content/uploads/2025/10/ECSS-E-ST-70-11C-Rev.1-%2815October2025%29.pdf), while only a failure of a function that's critical for the whole system starts it (5.7.5.6).

**A restart doesn't end it.** The server keeps it in a file of its own, because the database may be what's broken.

**Whoever starts work reads the switch right before,** and doesn't wait to hear about it. During safe mode, [events](../events/index.md) still arrive, and afakt still updates records from outside (proposed), but nothing starts. If the database is the cause, the updates wait too. Afterward, each part that starts work compares all its records, as it does after an outage.

**It's always visible.** It shows in `/readyz`, in `GET /api/v1/health`, on the server's screen in the web UI, and in the output of each command that talks to the server. It's also an alarm.

## The fault catalog

The fault catalog lists every known fault, with its scores, the faults that it can cause, and the settings for the fault manager. The build makes it from the [fault pages](/knowledge/engineering/faults/), one for each fault, and puts it into the server. The code has no list of its own. Each fault page gets these new fields (proposed):

| Field | Meaning | Default |
| --- | --- | --- |
| `x-afakt-fault-detection` | How afakt [notices the fault](detectors.md#faults-that-nobody-notices) | None, it's required |
| `x-afakt-fault-check-interval` | How often its [detector](detectors.md) checks | 30 seconds |
| `x-afakt-fault-check-time-limit` | How long one check may take | 5 seconds |
| `x-afakt-fault-failure-threshold` | Checks in a row that start the fault | 3 |
| `x-afakt-fault-success-threshold` | Checks in a row that end it | 2 |
| `x-afakt-fault-tries` | How often the subsystem tries | 3 |
| `x-afakt-fault-time-limit` | How long it may take in all | 1 minute |
| `x-afakt-fault-recovery` | The [recovery actions](recovery.md), in order, or the reason why there's none | None, it's required |
| `x-afakt-fault-restricts` | Functions to restrict | None |
| `x-afakt-fault-safe-mode` | Whether it starts safe mode | No |
| `x-afakt-fault-ends-work` | Why its response may end running work | None, so it may not |

## Tests that have to pass

- Each fault that a subsystem can report has a test. The test causes the fault and sees the report.
- For each detector, a test shows all three results, and that an unknown one doesn't end the fault.
- With the database stopped, the fault manager still answers, and refuses `launch-agent`.
- With three symptoms and no reported cause, the fault manager has the probable cause checked first.
- Each recovery action runs twice with the same result, and leaves running work and its files alone.
- When an action helps, the restriction ends without an alarm. Only damage that's happening right now raises one at once. When none helps, there's one alarm that lists what the fault manager tried.
- An action that has reached its limit doesn't run again, not even after a restart of the server.
- After a restart in safe mode, the server is still in safe mode.
- Work that was running before a restriction, or before safe mode, ends as usual.
- After a worker has had no connection for an hour, the server knows its active faults within 10 seconds.
