---
type: Architecture
title: Faults in workflows
description: How Temporal workflows and activities handle faults, who reports them, and what a workflow does after the last try.
x-afakt-id: 01maj9dz5xeh6ryvnzazm063f1
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-23T20:26:15Z"
tags: [afakt, faults, architecture]
sidebar: {label: Workflows, order: 3}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Faults in workflows

Most of afakt's work runs in Temporal workflows. The [fault handling standard](../../rules/fault-handling.md) applies there too, but Temporal already does a part of it: it tries again, and remembers where the work was. This page says which part is whose.

## The rules in Temporal

| Rule | In a workflow |
| --- | --- |
| Try at one level only | The activity's retry policy is that level. Libraries inside the activity don't try again, and neither does the whole workflow. |
| Limit the tries and the time | Each activity sets both. [Temporal's default](https://docs.temporal.io/encyclopedia/retry-policies) is to try forever. |
| Wait longer each time, with a random part | Temporal does the first, but adds nothing random. The activity wrapper does. |
| Do only what can run twice | This goes for every activity. A worker can die after the work is done, and before Temporal hears about it. |
| Notice silence | A [heartbeat](https://docs.temporal.io/encyclopedia/detecting-activity-failures) for long activities, and a time limit for each try of the others. |

## Who reports

Workflow code can't call the [`Reporter`](reports.md) itself. Temporal runs that code again after a restart, so it would report again. Two wrappers do it instead, one around activities and one around workflows. Each worker sets them up once, as Temporal interceptors, so nobody has to remember them.

| Wrapper | Sees | Reports |
| --- | --- | --- |
| Activity | Each try, with its error | `handling` after a failed try, and `ended` if a later one works |
| Workflow | Only the result after the last try | `unresolved`, with a short activity of its own |

The workflow's wrapper is also the only one that learns of a worker that died, because that try never returns.

**The activity has one duty: to name the fault.**

```go
return faults.Wrap(faults.GuestBootFails, workloadID, err)
```

- **A timeout has no error of its own,** so each activity says in advance which fault a timeout is.
- **Wrong input and refusals aren't faults.** They're marked as such, and nobody reports them.
- **Everything else is `unknown-failure`,** and goes to triage.

## After the last try

| Kind of work | What the workflow does | Example |
| --- | --- | --- |
| Someone is waiting for it | Cleans up, and ends with an error that names the fault | `workload create` |
| It can wait | Asks the fault manager every minute (proposed) if it may go on, until its own deadline | A scheduled agent launch |
| It has to finish | Reports `unresolved`, and then tries again at a slow, fixed interval | Destroying a virtual machine |

Waiting is what Temporal is good at. A waiting workflow needs no process, and survives a restart.

The last row changes something. Today, the cleanup after a failed create tries forever, and only the log says so.

**Before new work starts,** the workflow asks the fault manager with an activity. A [restriction](responses.md#restrictions) then works in the same way as a fault after the last try: the workflow ends or waits.

**If a [breaker](resilience.md#circuit-breakers) is open,** the activity fails without another try, because the next ones would fail too. The workflow goes on with the table above.

## Stuck workflows

A bug in workflow code doesn't end the workflow. By default, Temporal's [Go library](https://pkg.go.dev/go.temporal.io/sdk/worker) blocks it, and tries again until someone fixes the code. That's the right default, because the work then goes on. But no code runs that could report it.

So a [detector](detectors.md) in the server looks for workflows that can't go on, and reports `workflow-stuck` (proposed).

## What isn't a workflow

- **The fault manager, and its [recovery actions](recovery.md).** Temporal can fail too, and then something has to fix it.
- **Most detectors.** They [run as goroutines](detectors.md#goroutines-and-schedules), for the same reason.
- **The alarm about Temporal.** An agent's answer to an alarm is a workflow. So this alarm can't depend on Temporal. How it reaches someone is a question for alarm management.
