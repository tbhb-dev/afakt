---
type: Architecture
title: Concurrency
description: How parallel branches start and join, and which orders of events matter.
x-afakt-id: 01mb6k6zabern8mkqvh5yx8qpc
x-afakt-architecture-status: wip
generated:
  by: codex/gpt-6.3-astra
  at: "2027-01-01T01:00:39Z"
tags: [afakt, workflows, architecture]
sidebar: {label: Concurrency, order: 11}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Concurrency

Run the [repair graph](abstract-syntax.mdx) for ten pull requests. The collection step contains one body in the definition. Each item gets a separate [scope instance](configuration.md#identify-a-visit). In this proposal each item can make three repairs. One difficult patch can't spend another item's budget.

## Where can work overlap?

Use [structured concurrency](../../../terms/structured-concurrency.md). In the initial language, concurrent workflow execution requires [built-in compound steps](core-language.md#which-steps-can-contain-graphs). Consider a graph with a parallel step as its only entry. While one branch runs a research task, another prepares a workspace. After the join, the next step can use both results.

A scope must account for its children on success, failure, and cancellation. Even after cancellation, the scope must wait for its children to finish. Authors can't detach a branch, pass a future to another scope, or mark an arbitrary call as asynchronous.

Inside a Go workflow, the interpreter can use futures. An operation can also return an external task ID. For example, a submission step can finish while an agent still runs. Consult the [service contract](extensions.md) to learn how to check that task or request a stop. See the [invariant inventory](invariants.md) for separate checks.

## Which order matters?

An author can reorder named branches without changing the program. The interpreter needs a repeatable scheduling rule. For example, it could sort branch names before issuing commands. Completion order can still vary. Replaying the same recorded events must reproduce the same choice.

## Who starts the items?

Suppose the author extracts the graph into `components.graphs.repair`. The following fragment shows one possible use. The owner admits at most two items at a time and routes to the report after the batch finishes.

```jsonc
{
  "batch": {
    "kind": "foreach",
    "items": "inputs.pulls",
    "concurrency": 2,
    "body": { "$ref": "#/components/graphs/repair" },
    "next": "report"
  }
}
```

If a stop arrives while two items run, who prevents admission of a third? At a change of run, record which items have started, which results the owner accepted, and which operations can still act. A limit on concurrent work alone doesn't bound the total history of a large batch.

## When does a group finish?

Try a named branch per reviewer. Should the caller wait for every result or require every branch to succeed? Could it proceed with a quorum instead? A failed first reply separates first completion from first success. What outcome remains when success becomes impossible? What evidence breaks a tie when two replies arrive together?

Choose a result and account for unfinished work separately. The parent might select a winner before the losing reviewer releases the workspace. What evidence of [cleanup](failure-and-cancellation.md#what-remains-after-a-stop) does the service require before another writer can start?

Try expressing a race as a completion policy on a parallel step before introducing a separate step kind. If a custom predicate can inspect partial results, can the checker establish whether it can still become true?
