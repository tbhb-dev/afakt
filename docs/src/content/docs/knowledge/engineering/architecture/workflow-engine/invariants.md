---
type: Architecture
title: Workflow engine invariants
description: How to test the rules for concurrent branches in a workflow definition and a running instance.
x-afakt-id: 01mb7c6qmhekgb22q50gy0zbs2
x-afakt-architecture-status: wip
generated:
  by: codex/gpt-6.3-astra
  at: "2027-01-01T01:32:39Z"
tags: [afakt, workflows, architecture]
sidebar: {label: Invariants, order: 0.6}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Workflow engine invariants

Can a repair branch jump to the batch report while a sibling still runs? A checker can reject the route. Can a cancelled agent still write to the workspace? Answering that question takes evidence from the service that runs the agent.

This inventory starts with [structured concurrency](../../../terms/structured-concurrency.md). Each entry states a design requirement and a way to challenge it. The checks are proposals. A passing example alone can't prove a rule. Tests and diagnostics can cite each rule by its ID. Assign the next number when adding a rule. Moving a rule between sections preserves its ID.

## Check the definition

Check keys while reading the source. Resolve static references and check each expanded [graph](abstract-syntax.mdx). Report the source location of the offending use.

| ID | Invariant | Check and counterexample |
| --- | --- | --- |
| INV-001 | Each graph has one entry that resolves to a local step. | Reject a missing target or duplicate entry key. Detect duplicate keys before decoding into a map. |
| INV-002 | Each route targets a step in the same graph. Only the containing step routes in the parent after a child returns. | Resolve names in the local step map. Reject a repair that jumps to the outer report. |
| INV-003 | Only built-in compound steps introduce concurrent workflow branches. | Check the allowed bodies for each kind. Reject a call with a branch graph or an extension that declares a new kind of parallel body. |
| INV-004 | The type system excludes handles to live interpreter computations. | Check the types of inputs and outputs. Reject a return that lets the caller join a branch after its scope exits. |
| INV-011 | All names and string comparisons in the workflow language are [case-sensitive](concrete-syntax.md#case-sensitivity). | Give `build` and `Build` different destinations. Reorder the steps, save, and reload. Each reference must still reach its original target. |

A graph with one entry can start with a parallel step. Its branches can overlap. The number of active steps is a property of the [configuration](configuration.md).

## Check execution and recovery

Use a small model to explore transitions. Run the same cases against the interpreter and compare the [observable results](conformance.md).

| ID | Invariant | Check and counterexample |
| --- | --- | --- |
| INV-005 | Each outstanding operation in the interpreter belongs to one live scope instance. | Start the same repair body for two items. Reject an operation with zero or two owners. Deliver a reply for one item and check that only its invocation advances. |
| INV-006 | A scope can finish only after its child computations finish. | After branch A succeeds, cancel B and delay confirmation. Reject a trace where the scope exits while B still runs. |
| INV-007 | The containing step applies its completion and cancellation policies to each exit path. | Under a first-success policy, fail the first branch and let the second succeed. Cancel the parent during the join and check for unaccounted branches. |
| INV-008 | The same checked program and recorded inputs produce the same scheduling and join decisions on replay. | Reverse the declaration order of named branches while keeping the recorded event order fixed. Compare outgoing commands and arguments as well as the result. |
| INV-009 | Continuing as new preserves the identity and budgets of work that crosses the boundary. | Compare [visit and attempt counts](dynamic-semantics.mdx), pending timers, and accepted results before and after recovery. Redeliver a result and check that it can't settle another visit. |
| INV-012 | Changing the [storage of an ordinary value](extensions.md#who-chooses-how-to-store-serialized-data) preserves its type, value, and observable behavior in the language. | Run the same definition with inline and external storage. Change the threshold before replay and after Continue-As-New. Compare guard decisions, operation arguments, outcomes, and output presence. A storage reference exposed in place of the value violates the rule. |

For INV-009, a design can restrict when continuation is legal. If a join can't cross the boundary, test that the interpreter waits for it. A [reset](replay.md) raises a separate question about which decisions remain valid.

## Check the boundary with services

A task ID can name work in an external service. A workflow can keep that ID as data. The [operation contract](extensions.md) must say what completion means and how to observe or stop the work.

| ID | Invariant | Check and counterexample |
| --- | --- | --- |
| INV-010 | A cancellation request alone never establishes that an external writer has stopped. | Hold a write past cancellation. Check that the service requires evidence of release before it lets another task reuse the workspace. |

INV-006 covers computations in the interpreter. INV-010 concerns external effects, including writes already in flight when a worker stops. A checker can require a release operation on a path. A fault test can expose a service that reports release before the last write.

## Add a rule

State where the rule applies, identify the evidence a check needs, and give a failing case. Use the [verification principle](principles.md#prefer-established-verification-techniques) to choose a method. Record any assumptions or exploration bounds. Keep [properties an author declares](checking-definitions.md) for one workflow separate from requirements on the engine.
