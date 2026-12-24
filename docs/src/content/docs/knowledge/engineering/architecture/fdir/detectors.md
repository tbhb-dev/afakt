---
type: Architecture
title: Fault detectors
description: How afakt finds faults that no code path runs into, the contract that every detector follows, and what the shared runner does for it.
x-afakt-id: 01maj9dz5sf2xt1k22emnfcjdn
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T16:52:21Z"
tags: [afakt, faults, architecture]
sidebar: {label: Detectors, order: 2}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Fault detectors

<!-- cspell:words AUTOSAR -->

Code reports the faults that it runs into. A **detector** finds the others, such as a disk that's filling up, or a supervisor that doesn't answer. It's the same fault either way, with the same [catalog entry](responses.md#the-fault-catalog), and the same [report](reports.md). If both find it, it counts as one.

## The contract

A detector checks for one fault, and only looks:

```go
// Detector checks for one fault.
type Detector interface {
	Fault() Fault
	// Check says for each subject whether it has the fault.
	Check(ctx context.Context) ([]Result, error)
}

type Result struct {
	Subject Subject
	Status  Status // Unknown by default, Present, or Absent
}
```

- **It doesn't change anything,** so it can run at any time, and twice.
- **It returns every subject that it knows,** and not only those with the fault. A subject that doesn't exist anymore is `Absent`.
- **It says `Unknown` if it can't tell,** such as when its data is too old. An error means that every subject is unknown.
- **It doesn't count, wait, or report.** The runner does that.

If the subsystem can fix the fault, the detector has a second method:

```go
// Handler is a detector that can also try to fix the fault.
type Handler interface {
	Detector
	Handle(ctx context.Context, subject Subject) error
}
```

A `Handle` that returns no error doesn't end the fault. Only the next checks do. It fixes what's inside its own subsystem. For everything else, there are [recovery actions](recovery.md).

## The runner

Each process has one runner, which runs all its detectors. It does the parts that are the same for each, so that a detector can't get them wrong. The settings are in the catalog.

1. It calls `Check` at a fixed interval, with a time limit.
2. After enough checks in a row with `Present`, it reports the fault. One bad check alone may mean nothing.
3. If there's a `Handle`, it reports `handling` and calls it, with the limits and waiting times of the [fault handling standard](../../../../../../rules/engineering/fault-handling.yaml). Without one, or after the last try, it reports `unresolved`.
4. After enough checks in a row with `Absent`, it reports `ended`.

**`Unknown` never starts or ends a fault.** It isn't the same as healthy, though. If a detector doesn't know anything for the number of checks that a fault needs, the runner reports `detector-blind` (proposed), with the detector as its subject.

Kubernetes [checks containers](https://kubernetes.io/docs/concepts/workloads/pods/probes/) in the same way, with an interval, a time limit, two thresholds, and no action when the result is unknown. In cars, the AUTOSAR [Diagnostic Event Manager](https://www.autosar.org/fileadmin/standards/R22-11/CP/AUTOSAR_SWS_DiagnosticEventManager.pdf) does the counting for its monitors (7.7.3).

## Placement of detectors

It runs as close to the fault as possible. The subsystem that handles the fault can then fix it without help.

| Place | Finds | Example |
| --- | --- | --- |
| The subsystem that handles the fault | What it can see itself | A supervisor sees that the workload's disk is filling up |
| One level above | Silence, because a dead process can't send its own report | The worker notices that a supervisor doesn't answer |
| The server, using what's in [logs and metrics](../observability/index.md) | A trend, or a pattern across more than one subsystem | Sign-ins to one provider fail on every computer |
| Outside the server | That the server hangs or doesn't run anymore | The [watchdog](watchdog.md) calls `/healthz` |

**The [watchdog](watchdog.md) is the exception to the contract.** Because the fault manager is down too, the watchdog raises its alarm itself.

## Goroutines and schedules

**A detector is a goroutine** in the process where it belongs. Temporal, the database, and the connection to the server are some of what it checks, so it has to work when any of them is down. A check every 30 seconds would also fill the history in Temporal with nothing.

**A Temporal schedule is for two cases:** a check that takes minutes, or one that may run only once for more than one server. Detectors don't need that yet. The contract stays the same. An activity calls `Check`, and gives the results to the runner in the server.

**With `--local`,** the supervisor runs its own detectors, and writes their reports to the workload's log. The next `afakt` command notices a silent supervisor.

## A symptom isn't a fault

“Launches take twice as long as usual” says that something is wrong, but not what. A detector can't check for that, because it has no fault to name. A fault called “high latency” would only hide the cause.

Such a number is a [measure](../08-crosscutting-concepts.md#observability). It starts an investigation, and never an automatic response. The investigation is a [triage](../../../processes/fault-management/triage-a-failure.md), and ends with a new fault, a detector for a known one, or a defect.

## When nothing moves

Errors and silence aren't the only ways to fail. Every part can answer, without any error, and still nothing moves, because they're all waiting. A detector for this looks at each queue by itself, because work can wait in one while others move. It reports `nothing-starts` (proposed) for a queue when it finds three conditions together:

- **Work is waiting in this queue.** Without this, a quiet night looks like a fault.
- **Some of it could start right now.** There's room that fits it, and no [restriction](responses.md#restrictions) holds it back. Room on a Mac doesn't count for work that needs Linux. Without this, a full computer looks like a fault.
- **The oldest work that could start has waited too long,** such as three minutes (proposed).

**It belongs one level above the queue that it watches,** because a queue that's stuck can't notice that.

**It can't say what the cause is.** Unlike slow launches, though, it's more than a symptom, because work that could start doesn't. The response is an alarm. With it, the fault manager saves what each part is waiting for, and since when. That comes from the [lists of open waits](reports.md#the-faults-package), because each wait has to say it (`fault-handling-024`).

## Faults that nobody notices

Each fault page says how afakt notices the fault: `code`, `detector`, `level-above`, or `outside`. The list can be empty, and then only a person can notice it. afakt can't see those faults by itself, and the index of faults shows them.
