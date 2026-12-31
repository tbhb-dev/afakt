---
type: Architecture
title: Faults in workflows
description: How Temporal workflows and activities handle faults, who reports them, and what a workflow does after the last try.
x-afakt-id: 01maj9dz5xeh6ryvnzazm063f1
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T16:52:21Z"
tags: [afakt, faults, architecture]
sidebar: {label: Workflows, order: 3}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Faults in workflows

Most of afakt's work runs in Temporal workflows. The [fault handling standard](../../../../../../rules/engineering/fault-handling.yaml) applies there too, but Temporal already does a part of it: it tries again, and remembers where the work was. This page says which part is whose.

## The rules in a workflow

| Rule | In a workflow |
| --- | --- |
| Try at one level only | The activity's retry policy is that level. Libraries inside the activity don't try again, and neither does the whole workflow. |
| Limit the tries and the time | Each activity sets both. [The default in Temporal](https://docs.temporal.io/encyclopedia/retry-policies) is to try forever. One kind of activity is an exception: it only waits, and the wait can take days (proposed). It has no limit on its tries or its total time, but each try has a time limit. |
| Wait longer each time, with a random part | Temporal does the first, but doesn't add anything random. The activity wrapper does. |
| Do only what can run twice | This goes for every activity. The server's Temporal worker can finish the activity and crash before Temporal hears about it. |
| Notice silence | A [heartbeat](https://docs.temporal.io/encyclopedia/detecting-activity-failures) for long activities, and a time limit for each try of the others. |

**A wait is the exception when its end isn't the activity's to decide.** For example, an instance waits for a free worker, or a workflow waits for a workload that runs. A limit would give up on work that's still fine. The page of each workflow lists them. A message that has to arrive counts as work [that has to finish](#after-the-last-try).

## Who reports

Workflow code can't call the [`Reporter`](reports.md) itself. Temporal runs that code again after a restart, so it would report again. Instead, two wrappers do it, one around activities, and one around workflows. The server's Temporal worker installs these as interceptors alongside the [telemetry wrappers](../observability/instrumentation.md#the-wrappers). Nobody has to remember them.

| Wrapper | Sees | Reports |
| --- | --- | --- |
| Activity | Each try, with its error | `handling` after a failed try, and `ended` if a later one works |
| Workflow | Only the result after the last try | `unresolved`, with a short activity of its own |

If the server stops before an activity returns, the workflow's wrapper sees a timeout. For a silent workload worker, the server uses [missed reports](../workloads/scheduling.md#failures).

**The activity has one duty: to name the fault.**

```go
return faults.Wrap(faults.GuestBootFails, workloadID, err)
```

- **Because a timeout has no error of its own,** each activity says in advance which fault a timeout is.
- **Wrong input and refusals aren't faults.** They're marked that way, and nobody reports them.
- **Everything else is `unknown-failure`,** and goes to triage.

## After the last try

| Kind of work | What the workflow does | Example |
| --- | --- | --- |
| Someone is waiting for it | Cleans up, and ends with an error that has the name of the fault | `workload create` |
| It can wait | Asks the fault manager every minute (proposed) if it may go on, until its own deadline | A scheduled agent |
| It has to finish | Reports `unresolved`, and then makes one try at a time, at a slow, fixed interval, as `fault-handling-008` says | Destroying a virtual machine |

Waiting is what Temporal is good at. A waiting workflow doesn't need a process, and a restart doesn't end it.

**For a cleanup that has to finish, only the first run of the activity has the usual limit of tries.** After it, each slow check runs the activity with a limit of one try. From then on, only the workflow tries again, and the fault stays `unresolved` until a check works. Each run of the activity also has a time limit, and the fault that a timeout stands for. That way, rules 003, 004, 005, 008, and 018 hold.

**A loop like this starts a new run of its workflow now and then,** with `ContinueAsNew`, because Temporal [limits the history of a run](https://docs.temporal.io/workflow-execution/limits). The new run goes on with the slow checks, and doesn't repeat the first tries. Waiting for the fault manager's permission, with a question every minute, needs this too.

The last row changes something. Today, the cleanup after a failed create tries forever. Only the log says so.

**Before new work starts,** an activity of the workflow checks with the fault manager. A [restriction](responses.md#restrictions) then works in the same way as a fault after the last try: the workflow ends or waits.

**If a [breaker](resilience.md#circuit-breakers) is open,** the activity fails without another try, because the next ones would fail too. The workflow goes on with the table above.

## Stuck workflows

A bug in workflow code doesn't end the workflow. By default, the [Go library](https://pkg.go.dev/go.temporal.io/sdk/worker) from Temporal blocks it, and tries again until someone fixes the code. That's the right default, because the work then goes on. But no code runs that could report it.

For that, a [detector](detectors.md) in the server looks for workflows that can't go on, and reports `workflow-stuck` (proposed).

## What isn't a workflow

- **The fault manager, and its [recovery actions](recovery.md).** Temporal can fail too, and then something has to fix it.
- **Most detectors.** They [run as goroutines](detectors.md#goroutines-and-schedules), for the same reason.
- **The alarm about Temporal.** An agent's answer to an alarm is a workflow. Because of that, this alarm can't depend on Temporal. For now, it goes [only to the operator](../alarms/index.md#while-the-server-is-down), because the server can't start an agent without Temporal.
