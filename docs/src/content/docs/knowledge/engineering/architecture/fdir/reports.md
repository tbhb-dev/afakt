---
type: Architecture
title: Fault reports
description: The interface through which every part of afakt reports faults, what a report contains, and what happens to it when the server is down.
x-afakt-id: 01maj5xj13e3ash6er9pprcssr
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T07:53:37Z"
tags: [afakt, faults, architecture]
sidebar: {label: Reports, order: 1}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Fault reports

Every subsystem reports its faults through one Go interface. To tell the [fault manager](index.md) something, a subsystem has to use it.

```go
// Reporter tells the fault manager about a fault.
type Reporter interface {
	Report(ctx context.Context, report Report)
}
```

`Report` returns no error, because a subsystem couldn't do anything about it. It also never waits for the network or the database, so a report can't slow down the work that it's about.

## The `faults` package

Subsystems seldom call `Report` themselves. A Go package, `faults`, does it for them, so that the right way is also the shortest one. It has the first seven of these parts today:

| Name | What it does |
| --- | --- |
| `Fault` | One fault of the [catalog](responses.md#the-fault-catalog). The build makes them, and code can't make up another one. |
| `Wrap` | Adds a fault and its subject to an error. An error that already has a fault keeps that one, because it's closer to the cause. |
| `Call` | Tries something once, with a deadline, and reports a fault. Later, it also gets a [breaker and a bulkhead](resilience.md) (proposed). |
| `Retry` | Does the same more than once, and reports each state. The caller lists the faults that another try can fix. `Retry` returns any other error at once, and reports its fault as `unresolved`. The caller also gives the limits, until the catalog has them (proposed). |
| `NewHTTPClient` | Makes the HTTP client for requests inside `Call` or `Retry`. It ends a request when no data arrives for a time that the caller gives, and refuses one outside them. |
| `LogReporter` | A `Reporter` that writes each report as one line to a log. `unresolved` is an error, `handling` a warning, and `ended` is for information. |
| `Telemetry` | Records [a span and a duration](../observability/instrumentation.md#calls-that-leave-the-process) for each `Call` and `Retry` that has it in its options |
| `WaitFor` (proposed) | Waits for something that afakt started, up to a limit. A fault says what it means if the limit passes, and a short fixed text says what it waits for. |
| `Activity` (proposed) | Runs a [Temporal activity](workflows.md) with its limits |
| `Permit` (proposed) | The fault manager's permission to start new work. With `--local`, there's always one. |
| `Runner` (proposed) | Runs the [detectors](detectors.md) |

The [examples](examples.md) show each of them in use.

**`WaitFor` also keeps a list of the open waits in its process (proposed),** with the text, the subject, and the start of each. The `Reporter` there can read the list, and sends it when the fault manager asks. That happens when [nothing moves](detectors.md#when-nothing-moves).

## Report fields

| Field | Meaning | Example |
| --- | --- | --- |
| `fault` | The fault's name in the [fault catalog](responses.md#the-fault-catalog) | `guest-boot-fails` |
| `subject` | What has the fault | A workload, a worker, a secret, or a service such as the database |
| `state` | `handling`, `unresolved`, or `ended` | `unresolved` |
| `unavailable` | The [functions](responses.md#functions) that the subsystem can't offer for this subject now | `create-workload` |
| `since` | When the subsystem first noticed it | |
| `tries` | How often it tried to fix it | `3` |
| `last_error` | The text of the last error, without the fault's name and the subject. Never a secret, or text from a vendor's tool | `connection refused` |
| `source` | What found it | A detector, an activity, or a function |
| `trace_id` | Where to find [the details](../observability/index.md) | |

**The states:**

- **`handling`:** the subsystem is still trying, within its limits.
- **`unresolved`:** it has reached a limit, or there's nothing that it could try.
- **`ended`:** the subsystem has checked that the condition is over. That it did something about it isn't enough.

**The same fault on the same subject can come from two sources.** It's one fault, and it ends when a detector says so. Without a detector, it ends when each source has said so. A fault also ends when its subject doesn't exist anymore, such as a workload that afakt cleaned up.

**A report doesn't ask for a response.** The subsystem doesn't know what else is failing. It does know what it can't do anymore, and others may depend on that. In [_GN&C Fault Protection Fundamentals_](https://d2pn8kiwq2w21t.cloudfront.net/documents/GNC_Fault_Protection_Fundamentals.pdf), Robert Rasmussen gives both reasons: finding a fault is separate from deciding what to do, and the loss of an ability is the one effect that's never only local.

**A fault that isn't in the catalog can't be reported.** The build makes a Go constant for the name of each fault in the catalog. For an error that nobody expected, there's `unknown-failure` (proposed), with the subsystem as its subject. [Triage](../../../processes/fault-management/triage-a-failure.md) then finds out whether it needs a fault page, which adds it to the catalog.

## When to report

- **When the subsystem first notices the fault,** after its own filter. One missed check alone may mean nothing. Only the subsystem knows the number that does.
- **When the state or the unavailable functions change.** Another try isn't a change.
- **After every new connection to the server,** all faults that haven't ended.

The last point makes a lost report harmless. The fault manager works from what's true now, and not from a sequence of messages, much like a Kubernetes controller. A fault that started and ended while the server was away arrives once, as `ended`.

## Who reports

Only afakt's own long-running processes report. Each reports on itself and on what it runs, but not on anything else. The server checks that.

| Source | Path to the fault manager |
| --- | --- |
| Subsystems in the server | A function call |
| Workers | A message on the connection that each has to the server |
| Workload supervisors | A message on their own connection to the server |
| [Workflows](workflows.md) and their activities | On the worker, two wrappers, and then the worker's path |
| [Detectors](detectors.md) | Their runner, and then the path of the process that they run in |
| `afakt` with `--local`, and its supervisors | None. They write a line to the workload's log. Before the workload has a record, `afakt` only shows the fault. |

**The rest only show a fault, or have something watching them:**

| Source | What happens instead |
| --- | --- |
| `afakt` commands that use the server | They show the person the fault that the server names. If they can't reach the server, they say so. The [watchdog](watchdog.md) raises the alarm. |
| The web UI | The same. Errors in the browser itself go to the server as logs, and a detector can look for a pattern. |
| Workloads, and the agents in them | Because they may be hostile, it's up to the supervisor what a message or a silence means. An agent that finds something wrong files a work item. |
| Agents and people who answer an alarm | They confirm or reject the probable cause. They can't report a fault, or end one. |

**Silence is a fault too.** When a worker's or a supervisor's connection ends, the server reports that itself. It doesn't assume that the workload has ended.

## Without the fault manager

It runs inside the server's process, so it's gone only when the server is.

- **Workers and supervisors go on.** They handle their own faults, and never need the fault manager's permission for work that's running. Each keeps its reports, at most 100 (proposed), and drops ended ones first. If it has to drop others too, the next complete list repairs the loss.
- **After reconnecting, each sends a complete list of its current faults.** The list replaces only the earlier reports from that same source. A restriction that rests on another source's report, or that a person has to end, stays.
- **The server starts it first,** before anything that accepts work. New work has to wait until it's ready.
- **It doesn't need the database to decide,** because the database may be what's failing. The current faults are in memory, and come back with the reports after a restart. The database has the history for people and agents. While it's down, the history has a gap, and the server's log has the reports.
- **If it crashes, the server stops with it,** and the computer's service manager starts the server again. If it hangs, `/healthz` fails too (planned), and the [watchdog](watchdog.md) has the service manager restart the server.
