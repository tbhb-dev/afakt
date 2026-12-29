---
type: Architecture
title: Automatic recovery
description: How afakt fixes a fault by itself before it asks for help, what makes that safe, and when it stops trying.
x-afakt-id: 01majbgd5rfbp84kyq1cff1axq
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T16:52:21Z"
tags: [afakt, faults, architecture]
sidebar: {label: Recovery, order: 5}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Automatic recovery

afakt tries to fix a fault by itself before it asks for help. That goes for a fault inside one subsystem, and also for one that affects more than one subsystem.

1. **The subsystem tries,** within its limits. The [fault handling standard](../../../../../../rules/engineering/fault-handling.yaml) has the rules.
2. **The fault manager contains it,** if new work would make it worse or fail. It [restricts](responses.md#restrictions) that work, and only while it's needed.
3. **The fault manager starts a recovery action,** the one that interrupts the least, and if that doesn't help, it takes the next one.
4. **A check says if it worked.** If so, the restriction ends, and nobody gets an alarm, except for [damage that's happening right now](#when-it-stops).
5. **An alarm goes to an agent** when the fault manager runs out of actions. The agent may do more than the fault manager, and asks a person last.

A restriction only gains time. It doesn't fix anything.

## Recovery actions

The subsystem that's responsible for a part also fixes it. The only choices for the fault manager are when, and in which order. It has no code of its own for any part.

```go
// Action is one way to fix something.
type Action interface {
	Name() string
	Run(ctx context.Context, subject Subject) error
}
```

Each subsystem registers its actions at the start. For a part on another computer, the order goes over the worker's connection. The [fault page](responses.md#the-fault-catalog) lists the actions for its fault, from the smallest to the largest:

| Size | Interrupts | Example (proposed) |
| --- | --- | --- |
| Free something | Nothing | [The disk fills up](../../faults/mac-disk-full.md): delete saved images that no workload uses |
| Restart one part | The work in that part | [A workload's container service stops](../../faults/container-service-stops.md): start it again |
| Restart the server | Every request to it, and the model calls that go through it | [A built-in service stopped](../../faults/built-in-service-fails.md) |

Running workloads keep going through any of the three, because each has a process of its own. On each computer, the service manager starts `afakt-server` or `afakt-worker`, which become separate programs. A worker doesn't depend on the server for its restart.

**Restarting the server isn't safe yet.** With a folder for data, the built-in Temporal keeps its jobs in a file. Tests show that a waiting one goes on after a stop or a `SIGKILL` and a new start, that a finished launch keeps its result, and that a running worker goes on with the new server. But a running launch [ends as `lost`](../../faults/remote-worker-unavailable.md#cause) when the server is away for more than some seconds. A queued launch with a repository [fails after each restart](../../faults/server-crash.md#effect). Without a folder, a restart still [clears all jobs](../../faults/agent-result-lost.md). Until tests show that a restart is safe, this step is for the agent or person who has the alarm. A server that hangs is different, and the [watchdog](watchdog.md) restarts it.

Trying the smallest restart first comes from research at Stanford on [microreboots](https://www.usenix.org/legacy/event/osdi04/tech/full_papers/candea/candea_html/). A small restart is so cheap that trying it makes sense even if it may not help (sections 1 and 4).

**An action isn't another retry.** The subsystem has already tried the same thing again. An action changes something first.

## What makes an action safe

- **It can run twice,** with the same result.
- **It never deletes what may be someone's work.** It may delete only what afakt can make or download again.
- **It deletes only what it has found and named.** If a list is empty or unreadable, it doesn't delete anything. At Google, automation that took [a wrong sign for “unused”](https://sre.google/sre-book/automation-at-google/) once wiped a cluster's disks.
- **It ends running work only if the fault page gives the reason.**
- **A part that restarts doesn't keep anything important in memory.** Otherwise the restart itself loses something.
- **It can't make up for damage.** A restart doesn't repair a broken database file, so that fault has no action, and goes to [safe mode](responses.md#safe-mode).

**Workloads may be hostile,** so a fault that only a workload shows never starts an action on something that it shares with others. Otherwise a workload could have the server restarted.

## If the cause is only probable

The fault manager can find a [probable cause](responses.md#finding-a-common-cause) that nobody reported. Before it does anything about it, it has the cause's [detector](detectors.md) check right away. A check doesn't change anything, so it's always safe.

| The detector says | The fault manager |
| --- | --- |
| Present | Treats it as a fault, with all its actions |
| Absent | Drops it, and goes on with the next one |
| Unknown, or there's no detector | Restricts new work, and runs only actions that interrupt nothing |

## When it stops

Automatic recovery can do harm by itself. It can restart something forever, or do the same wrong thing everywhere. Limits (proposed) guard against that:

| Limit | Reason |
| --- | --- |
| Each action runs once for a fault. Then the checks decide. | An action that didn't help won't help the second time. |
| One action at a time for a subject, and for anything that it shares | That way, two actions can't work against each other. |
| One worker's computer at a time | A wrong action can't take them all down. |
| The same action on the same subject three times in an hour, and the server once in an hour | Something that keeps coming back isn't fixed. |

At a limit, the fault manager raises an alarm, and the restriction stays. The count for the server's restart is in a file, because it has to still be there after that restart. Erlang's supervisors have [the same kind of limit](https://www.erlang.org/doc/system/sup_princ.html): after more restarts in a short time than they allow, they give up and hand the problem one level up.

**Damage that's happening right now raises an alarm at once.** Recovery starts then too. How soon someone has to act on an alarm belongs to [alarm management](../alarms/index.md#levels).

## Trying out a new action

A new action starts in observe mode (proposed). The fault manager writes to the history what it would have done, and does nothing. Someone switches the action on after these two have happened:

- A test caused the fault, and the action fixed it.
- The history shows that afakt wouldn't have started it for the wrong reason.

The flight software of the National Aeronautics and Space Administration (NASA) does this too. In its [Limit Checker](https://github.com/nasa/LC), each response has a passive mode, which checks and never acts.

## What people see

- **Every action is in the history,** with its fault, its subject, and the result of the checks after it. One that worked is no secret.
- **The error that refuses new work says that afakt is fixing it,** and what it's doing.
- **A fault that afakt fixes again and again becomes a [problem](../problem-management/index.md).** Recovery keeps afakt going, but the cause is still there.

## How it grows

Every fault page has recovery actions, or the reason why afakt can't fix the fault by itself. The index of faults shows both, so the gaps are easy to find.

When an agent has fixed the same fault twice in the same way, that's a candidate for a new action. [Triage](../../../processes/fault-management/triage-a-failure.md) files the work item. This way, there are fewer alarms over time.

## Recovery isn't a fallback

Recovery brings back the normal way. A [fallback](resilience.md#fallbacks) replaces it with another one, and still needs a decision. Starting a workload on another worker is neither: every worker is the normal way.
