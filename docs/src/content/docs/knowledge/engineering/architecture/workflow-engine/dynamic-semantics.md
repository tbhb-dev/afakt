---
type: Architecture
title: Dynamic semantics
description: What one step of a workflow can change and when it can run.
x-afakt-id: 01mb6k6zabfhjskcfvqrf7qd1j
x-afakt-architecture-status: wip
generated:
  by: codex/gpt-6.3-astra
  at: "2027-01-01T00:26:00Z"
tags: [afakt, workflows, architecture]
sidebar: {label: Dynamic semantics, order: 6}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Dynamic semantics

When a worker loses a reply, did the workflow return to the step? Did the interpreter start another attempt? Or did Temporal deliver the same Activity again? The answer determines which budget changes.

## Units of repetition

| Unit | What starts it | What it retains |
| --- | --- | --- |
| [Visit](control-flow.mdx) | Control enters a step within a scope instance | Step identity, visit number, and resolved input |
| [Attempt](failure-and-cancellation.md) | The interpreter starts work or retries within a visit | Visit identity, attempt number, and the outcome when known |
| Activity delivery | Temporal dispatches an Activity Task | The identity of the operation invocation that the Activity serves |

One visit can span a series of [transitions](computational-model.mdx). For example, the interpreter can schedule separate Activities to submit a task and read its result within one attempt. Replay uses the recorded results without starting another attempt. With four visits and three attempts per visit, a call has at most twelve logical attempts in that scope instance. External writes need their own guarantees.

## What can a step do?

This inventory guides the design of individual step kinds. Which behaviors apply depends on the kind. The order of checks within each row remains open.

| Point | Candidate behavior | Question for the checker |
| --- | --- | --- |
| Entry | Resolve the local name, visit budget, and guard | Does skipping a step consume a visit? |
| Binding | Bind input values and check types | Is the referenced [output available](data-flow.md) on every incoming route? |
| Authorization | Check policy before dispatch | Can the service still refuse a stale request when it acts? |
| Execution | Start an attempt or open [child scopes](concurrency.md) | What can repeat after a lost reply? |
| Waiting | Track timers, outstanding calls, and cancellation requests | What happens if a result and a deadline arrive together? |
| Settlement | Record one outcome and any output or error | Can a second delivery change the result? |
| Exit | Route to a peer or return to the owner | Are there missing or overlapping routes? |
| Recovery | Restore the [configuration](configuration.md) and reconcile pending effects | Does the same evidence permit the same next steps? |

A retry policy makes sense on a call. Repeating a group could repeat a successful write in a sibling branch. Specify what happens to those effects before allowing a whole group to retry.
