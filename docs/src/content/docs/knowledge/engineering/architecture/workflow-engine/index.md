---
type: Architecture
title: Workflow engine
description: Open questions about the workflow language, its interpreter and how afakt would run it on Temporal.
x-afakt-id: 01mb6k6zabe81az9wwvgfcv6sc
x-afakt-architecture-status: wip
generated:
  by: codex/gpt-6.3-astra
  at: "2027-01-01T01:00:39Z"
tags: [afakt, workflows, architecture]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Workflow engine

Suppose a workflow starts two checks. One fails while the other still runs. Should the workflow wait for the second result? What if a worker restarts before the result arrives?

Start with the [design principles](principles.md). The [invariant inventory](invariants.md) pairs each proposed guarantee with a way to test it. Use the [open questions](open-questions.md) to find a design choice and a case that could settle it. The [workflow engine references](../../../processes/workflow-engine/references.md) give starting points for answering them.

## Follow a repair

Read the [definition](abstract-syntax.mdx#example-repair-cycle), then count [three repairs and four checks](control-flow.mdx#example-visit-limit). Inspect the [second visit](configuration.md#identify-a-visit) before its result arrives. Compare [a retry after downtime](failure-and-cancellation.md) with a new visit. Run the graph [once per pull request](concurrency.md).

The [step inventory](dynamic-semantics.mdx) collects the behaviors under discussion. The examples use provisional field names.

## The workflow language

| Concept | Scope |
| --- | --- |
| [Computational model](computational-model.mdx) | How a program runs and what each observer can tell from the result. |
| [Temporal execution foundations](temporal-foundations.md) | What Go and Temporal provide and which guarantees the language must define. |
| [Core language](core-language.md) | Which operations need a rule in the language and which can use existing rules or call an activity. |
| [Abstract syntax](abstract-syntax.mdx) | The parts of a workflow definition and how they fit together. |
| [Types and bindings](types-and-bindings.md) | How a step refers to a value and what it can do with that value. |
| [Static semantics](static-semantics.md) | Which mistakes the engine can detect before a workflow starts. |
| [Dynamic semantics](dynamic-semantics.mdx) | What one step of a workflow can change and when it can run. |

## Steps in a run

| Concept | Scope |
| --- | --- |
| [Control flow](control-flow.mdx) | How a workflow chooses a path, repeats a step, and finishes. |
| [Data flow](data-flow.md) | How values pass between steps and across repeated visits to a step. |
| [Effects](effects.md) | How a workflow requests work outside the interpreter and receives the result. |
| [Events and waits](events-and-waits.md) | How the engine matches an event to a waiting instance. |
| [Concurrency](concurrency.md) | How parallel branches start and join, and which orders of events matter. |
| [Failure and cancellation](failure-and-cancellation.md) | How a failure or a request to stop affects work in progress. |
| [Child workflows](child-workflows.md) | How a workflow starts another workflow and who can act on a child's behalf when its parent finishes. |

## Programs and instances

Start with the [abstract syntax](abstract-syntax.mdx) of a definition. Suppose two checks finish and a third branch waits for an answer. What happens if the workflow continues as new?

| Design area | Question |
| --- | --- |
| [Program representation](intermediate-representation.md) | What can the interpreter derive once for every instance of the same definition? |
| [Instance identity and lifecycle](instance-lifecycle.md) | Which work belongs to this instance across Temporal runs? |
| [Configuration](configuration.md) | What can happen next? |
| [Instance history](instance-history.md) | What happened and what evidence can each observer see? |
| [Persistence and recovery](replay.md) | What must a replacement worker recover to continue? |

## Interpreter and runtime

| Concept | Scope |
| --- | --- |
| [Execution model](execution-model.md) | How the interpreter and the Temporal workflow divide the work of running a definition. |

## Writing and checking programs

| Concept | Scope |
| --- | --- |
| [Concrete syntax](concrete-syntax.md) | How people and tools write and exchange workflow definitions. |
| [Checking workflow definitions](checking-definitions.md) | How an author could test a promise about a workflow before running it. |
| [Diagnostics](diagnostics.md) | How an author locates a mistake and an operator explains a run. |
| [Conformance](conformance.md) | What evidence shows whether a run follows the rules of the language. |

## Extending the engine

| Concept | Scope |
| --- | --- |
| [Extension points](extensions.md) | What an extension must tell the interpreter and the checker. |
| [Integration with afakt](afakt-integration.md) | Where the workflow engine needs other parts of afakt and how to justify each dependency. |

## Managing workflows

| Concept | Scope |
| --- | --- |
| [REST API](rest-api.md) | Which operations afakt should expose for workflow definitions and instances. |
| [Agent tools](agent-tools.md) | How agents could use `af` and afakt's Model Context Protocol (MCP) server. |
