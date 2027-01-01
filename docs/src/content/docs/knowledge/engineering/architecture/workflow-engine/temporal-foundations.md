---
type: Architecture
title: Temporal execution foundations
description: How a Go interpreter can use Temporal to run workflow definitions and what the language must promise its authors.
x-afakt-id: 01mb7102taesws91fqam5zz668
x-afakt-architecture-status: wip
generated:
  by: codex/gpt-6.3-astra
  at: "2027-01-01T03:17:18Z"
tags: [afakt, workflows, architecture]
sidebar: {label: Temporal execution foundations, order: 1.5}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Temporal execution foundations

An agent sends a question and waits until noon for an answer. The answer arrives as the timer expires. The worker restarts before the agent sees a result. Which answer counts, and how can the agent tell?

In the proposed design, one Go interpreter runs [workflow definitions](../../../terms/workflow-definition.md) as data on Temporal. Each definition describes a typed graph with a revision. A worker runs the interpreter's Temporal Workflow code. Authors can change the graph without generating Go code for each definition. A [system workflow](../../../terms/system-workflow.md) such as the agent dispatcher can use Temporal directly.

## Follow a question through a run

The [computational model](computational-model.mdx) describes a configuration and the transitions it permits. The example leaves the choice of [core language](core-language.md) constructs open.

### What if the service posts the question twice?

Workflow code can use Go to check a guard and choose a branch. To post the question to an outside service, it can schedule a [Temporal Activity](../../../terms/temporal-activity.md). A worker might post the question and lose the reply. A retry can then post it again.

If the author needs one visible question, what keeps both attempts from creating separate records? A service that accepts a unique question ID could return the existing record on retry. Without that guarantee, a missing reply leaves the outcome uncertain. An Activity heartbeat can report progress and let a long task learn of cancellation. It can't establish which writes the service committed. See [faults in workflows](../fdir/workflows.md).

### Deliver an answer

The caller's purpose determines which [Temporal message](https://docs.temporal.io/develop/go/workflows/message-passing) fits.

- **Signal.** Send an answer asynchronously. A successful send tells the caller that Temporal accepted the message. The interpreter still has to match the answer to a question.
- **Update.** Ask the workflow to accept an answer and return a result. A validator can reject the request before acceptance. The caller can wait for completion to learn whether the handler applied the answer.
- **Query.** Read the current question or its status without changing workflow state.

If the recipient might have to start, Signal-With-Start and Update-With-Start combine a message with a possible start. The choice of Workflow ID and the policies for an existing or closed execution matter. Should a late answer ever start a new execution after the question closed?

### Choose between the answer and the deadline

Workflow code uses the Temporal clock and a durable timer. While the workflow waits, the worker can run other workflows. When work resumes, both the answer and the timer may be ready. An author might want the answer to count if the service received it before noon, even if the interpreter saw the timer first.

That rule needs evidence of when the service received the answer. A rule based on which event the interpreter processed first needs different evidence. The [rules for each transition](dynamic-semantics.mdx) must say which outcomes the author can rely on. The [execution model](execution-model.md) must show how the Go code selects one.

### Recover the choice

After a restart, a worker can replay Workflow code against the Event History in Temporal. The code must issue commands compatible with that history. Use deterministic Go operations in Workflow code. For example, if the order of two branches matters, give them an explicit order instead of relying on Go map iteration.

Replay can succeed even if the interpreter matched an answer to the wrong question. [Check the choice](../../../processes/workflow-engine/verification/plan-a-check.md) against the question ID, the deadline rule, and the result the agent saw. Check replay separately against a recorded history.

## Carry an open question into a new run

Each question adds events to the history. [Continue-As-New](https://docs.temporal.io/develop/go/workflows/continue-as-new) starts a new run with the same Workflow ID, a new Run ID, and a fresh history. The interpreter chooses what to pass as input. For an open question, consider passing the definition revision and the question ID. What about the original deadline and any answers the interpreter already counted? Starting a fresh wait of the original duration could extend the deadline.

Before continuing, finish active message handlers and drain buffered Signals in the Go workflow. What happens to an answer that arrives during that handoff? Test a delivery on each side of the boundary and a duplicate after it. The [durability rules](replay.md) need to say when the same afakt instance continues.

Temporal limits [history and payload sizes](https://docs.temporal.io/workflow-execution/limits). Measure the event count per question and the size of the next input. A list of past answers can exceed the payload limit even with a short history.

## Track work after the reply

Suppose the workflow starts a [child workflow](https://docs.temporal.io/develop/go/workflows/child-workflows) to gather evidence. The parent close policy can let the child continue. Other policies tell Temporal to terminate the child or request cancellation when the parent closes. Count the events that starting and tracking children add to the parent's history. Who can stop a child that continues after the parent replies?

After requesting cancellation, the parent might wait for confirmation that the child stopped. A write the child sent can still reach the service later. Must the agent wait for that write to settle before replying? See [failure and cancellation](failure-and-cancellation.md).

## What could one step express?

An author might write one instruction to receive an answer by noon. A handler could buffer answers by question ID while a timer tracks the deadline. An answer can arrive before the wait begins or twice at noon. Which deliveries count?

Try expressing that instruction with simpler steps. Compare the traces for the caller, the operator, and the service after a restart or a change of run. If the traces differ, identify the missing guarantee before adding a [new rule](principles.md#give-a-new-rule-a-counterexample).
