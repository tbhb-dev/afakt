---
type: Index
title: Fault detection, isolation, and recovery
description: How afakt notices failures while it runs, finds what they have in common, and responds. For people and agents who build it.
status: draft
updated: "2026-12-24"
tags: [afakt, faults, architecture]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Fault detection, isolation, and recovery

<!-- cspell:words AUTOSAR FDIR -->

These pages describe how afakt handles [faults](/knowledge/engineering/faults/) while it runs. Each part of afakt deals with its own, and reports them to a **fault manager** in the server. Decisions on everything that affects more than one part belong to the fault manager. Nobody has built it yet. [Today](#today) says what exists.

## The whole in five minutes

![Inside afakt server, the secrets service, the workloads service, and the LLM gateway run and send reports to the fault manager. Workload supervisors on other computers send theirs over their connection to the server. Before new work, each part of the server has to find out from the fault manager whether it may start. The fault manager tells the parts of the server, and the supervisors and workers, to recover. It reads the fault catalog and writes a history to the database. Safe mode stays in a file that it keeps. It also raises alarms. They go to an agent, and to a person if the agent can't finish. If they're urgent, both get them at once.](./overview.d2)

- **A subsystem handles its own faults first,** within a fixed number of tries and a time limit. The [fault handling standard](../../../../../../rules/engineering/fault-handling.yaml) has the rules.
- **It [reports](reports.md) each one,** even if it fixed it. A report says what's wrong and what the subsystem can't do now. It doesn't say what others should do.
- **Code doesn't run into every fault. [Detectors](detectors.md) find the others,** such as a disk that's filling up. They all follow one contract, and report in the same way.
- **[Workflows](workflows.md) leave the tries to Temporal,** and wrappers report for them.
- **[Resilience patterns](resilience.md),** such as retries and circuit breakers, come as shared code. Fallbacks aren't one of them.
- **[Examples](examples.md) show a bad and a good way** for each place where a fault can start.
- **The fault manager [looks for a common cause](responses.md#finding-a-common-cause),** using the links in the [fault catalog](responses.md#the-fault-catalog). It responds to the cause, and not to each symptom.
- **It tries to [fix the fault](recovery.md) first,** with the action that interrupts the least. Meanwhile, it [stops new work](responses.md#restrictions) that the fault would hurt. Work that's already running goes on.
- **[Safe mode](responses.md#safe-mode) stops all new work.** afakt can start it by itself, but only a person can end it.
- **The [watchdog](watchdog.md) watches the server itself.** It's a separate program, `afakt-watchdog`, that notices when the server hangs.
- **The [observer](observer.md) watches the server's computer** from another one. It's a program too, `afakt-observer`.
- **When afakt can't fix the fault, an alarm calls for help.** It goes to an agent, and to a person if the agent can't finish. In [five urgent cases](../alarms/index.md#levels), both get it at once. An alarm from the observer goes only to a person, because an agent can do little for a computer that's off. While the server [can't start an agent](../alarms/index.md#while-the-server-is-down), its own alarms go only to a person too. These pages say only when the fault manager raises one. What an alarm looks like, its urgency, and how it reaches someone belong to [alarm management](../alarms/index.md).

## An example

On one Mac, within two minutes, there are three failures: two [guests stop answering](../../faults/guest-stops-answering.md), and a new workload [fails to start](../../faults/guest-boot-fails.md).

1. Each supervisor reports the fault, and its workload goes on. The worker tries the new workload again, and then reports that too.
2. One fault can cause all three, according to the fault catalog: [the Mac is short of memory](../../faults/mac-memory-short.md). It's only a probable cause, because the reports so far don't include that.
3. The fault manager stops new workloads on that Mac, and has the detector for short memory check right away. It says that the fault is there.
4. New workloads start on other workers. On this Mac, afakt can't free anything without ending someone's work, so there's no action to try.
5. When a workload ends, there's enough memory again. The detector says so, and new workloads start on this Mac too.
6. If that takes too long, there's one alarm, with the cause and all three reports in it, instead of three alarms.

Without a fault manager, each part tries again on its own. That adds load to a Mac that has too much already, and a person has to notice what the three have in common.

## Who handles what

| Level | Handles | Hands over |
| --- | --- | --- |
| Subsystem | Faults that it can fix without affecting another one | After its last try, or at its time limit |
| Fault manager | Faults that affect more than one subsystem, or that one couldn't fix | When it has run out of recovery actions, or has reached a limit |
| Agent | Alarms, with the actions that it's allowed to take | When it can't fix the fault, or may not |
| Person | Everything else, and the end of safe mode | |

**The subsystems are the parts of afakt in its hierarchy of systems (proposed),** the same one that the requirements use. Each fault belongs to the one that has to handle it. A lot of conditions are outside afakt, such as a full disk, so the place of the condition doesn't decide. If more than one subsystem has to handle a fault, it belongs to the lowest one that contains them all.

Spacecraft work this way. The [European standard for operating them](https://ecss.nl/wp-content/uploads/2025/10/ECSS-E-ST-70-11C-Rev.1-%2815October2025%29.pdf) puts the handling at the lowest possible level, and hands a failure up when that level can't handle it (5.7.5.2). The Jet Propulsion Laboratory of the National Aeronautics and Space Administration (NASA) gives a fault to a subsystem only if that can recover [without affecting another one](https://s3vi.ndc.nasa.gov/ssri-kb/static/resources/05-2750.pdf).

## What's settled

Decisions exist only for these points. Everything else on these pages is a proposal, and (proposed) marks the choices to look at first.

- The server has a subsystem that collects fault reports, and decides on responses that affect more than one subsystem.
- The other subsystems must all use one standard interface to it.
- A standard says how a subsystem handles faults inside itself.
- Alarms go to an agent, and to a person if the agent can't finish. In five urgent cases, both get them at once.
- afakt tries to fix a fault by itself first, when that's possible.
- There's a safe mode. Only a person can end it.
- New work needs a permit from the fault manager, and code that forgets to ask doesn't compile.
- A separate program, `afakt-watchdog`, notices when the server hangs. It may restart it by itself, at most once in an hour. If the server stays down, it starts an agent.
- A program on another computer, `afakt-observer`, notices when the server's computer is down.

## Today

`GET /readyz` checks Temporal, NATS, and PostgreSQL if they run outside the server. It also checks that [the server's own files](../../faults/server-folder-deleted.md) and, when the server allows Unix sockets and has a path for it, [`link.sock`](../../faults/model-socket-missing.md) are still there, but not whether the built-in services still work. No part of afakt collects faults or links them. afakt doesn't raise alarms either. Each subsystem has its own way to try again, and some never report that they gave up. [Losing NATS](../../faults/nats-down.md) is an example.

## Without a server

Workloads with `--local` have no fault manager. The subsystem's own handling is all there is, and it works the same. Reports go into the workload's log, and the command shows the fault to the person. The first version of `--local` needs only the [standard](../../../../../../rules/engineering/fault-handling.yaml) and the [report](reports.md), not the fault manager.

## Names

- **FDIR** is the usual short form in space engineering of Fault Detection, Isolation, and Recovery (FDIR). The “R” is recovery here, as in the European standard. The draft [Fault Management Handbook](https://www.nasa.gov/wp-content/uploads/2015/04/636372main_NASA-HDBK-1002_Draft.pdf) from NASA has “response.”
- **Isolation** means finding where the cause is, as in the NASA handbook. In the European standard, it means keeping a failure from spreading. These pages call that containment.
- **Fault manager (proposed)** is the part of the server. [Fault management](../../../processes/fault-management/index.md) is what people and agents do. They analyze changes and write the fault pages. They also look into failures.
- **The fault catalog (proposed)** is the set of all known faults, as data in the server. The build makes it from the [fault pages](/knowledge/engineering/faults/), which people and agents write and read. In space engineering, there isn't one agreed name for it. The European standard mentions “FDIR tables,” and calls the analysis behind them a Failure Modes, Effects, and Criticality Analysis (FMECA).
- **System health management** is the wider discipline. It also covers design that prevents failures, forecasts, and learning from failures.
- **Function (proposed)** is something that a subsystem does for others. AUTOSAR, the standard for software in cars, uses the word in the same way.
- **Restriction (proposed)** means that a function doesn't start new work. AUTOSAR says “inhibition.” Kubernetes says “cordon,” but only for a whole machine.
- **Safe mode** has nothing to do with embedded and hosted mode, which say where the server's services run.

## Later

- **Fallbacks.** The fault manager doesn't switch to another secret, model, or store. The [secrets design](../secrets/failures.md#rules) rules that out for secrets. For everything else, there isn't a second choice yet.
- **Pausing a running agent.** The [secrets design](../secrets/failures.md#running-agents) has the server pause a launch while its secret doesn't work. That's a response across subsystems, so the fault manager would do it.
- **More than one server.** Each would need the others' reports and restrictions.
- **Forecasts,** such as a disk that's going to be full tomorrow.
