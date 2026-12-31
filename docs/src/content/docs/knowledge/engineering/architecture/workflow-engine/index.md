---
type: Architecture
title: Workflow engine
description: Open questions about the workflow language, its interpreter and how afakt would run it on Temporal.
x-afakt-id: 01mb6k6zabe81az9wwvgfcv6sc
x-afakt-architecture-status: wip
generated:
  by: codex/gpt-6.2-sol
  at: "2026-12-31T22:36:26Z"
tags: [afakt, workflows, architecture]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Workflow engine

Suppose a workflow starts two checks. One fails while the other still runs. Should the workflow wait for the second result? What if a worker restarts before the result arrives?

Start with the [design principles](principles.md). Use the [open questions](open-questions.md) to find a design choice and a case that could settle it. The [workflow engine references](../../../processes/workflow-engine/references.md) give starting points for answering them.

## The workflow language

| Concept | Scope |
| --- | --- |
| [Computational model](computational-model.mdx) | How a program runs and what each observer can tell from the result. |
| [Temporal execution foundations](temporal-foundations.md) | What Go and Temporal provide and which guarantees the language must define. |
| [Core language](core-language.md) | Which operations need a rule in the language and which can use existing rules or call an activity. |
| [Abstract syntax](abstract-syntax.md) | The parts of a workflow definition and how they fit together. |
| [Types and bindings](types-and-bindings.md) | How a step refers to a value and what it can do with that value. |
| [Static semantics](static-semantics.md) | Which mistakes the engine can detect before a workflow starts. |
| [Dynamic semantics](dynamic-semantics.md) | What one step of a workflow can change and when it can run. |

## Steps in a run

| Concept | Scope |
| --- | --- |
| [Control flow](control-flow.md) | How a workflow chooses a path, repeats a step, and finishes. |
| [Data flow](data-flow.md) | How values pass between steps and across repeated visits to a step. |
| [Effects](effects.md) | How a workflow requests work outside the interpreter and receives the result. |
| [Events and waits](events-and-waits.md) | How the engine matches an event to a waiting instance. |
| [Concurrency](concurrency.md) | How parallel branches start and join, and which orders of events matter. |
| [Failure and cancellation](failure-and-cancellation.md) | How a failure or a request to stop affects work in progress. |
| [Child workflows](child-workflows.md) | How a workflow starts another workflow and who can act on a child's behalf when its parent finishes. |

## Interpreter and runtime

| Concept | Scope |
| --- | --- |
| [Durability and replay](replay.md) | What the engine must keep across worker restarts and which choices replay must reproduce. |
| [Intermediate representation](intermediate-representation.md) | What the interpreter needs from a checked definition and what it can derive for itself. |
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
