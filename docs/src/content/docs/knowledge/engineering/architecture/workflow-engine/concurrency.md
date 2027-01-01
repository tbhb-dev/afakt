---
type: Architecture
title: Concurrency
description: How parallel branches start and join, and which orders of events matter.
x-afakt-id: 01mb6k6zabern8mkqvh5yx8qpc
x-afakt-architecture-status: wip
generated:
  by: codex/gpt-6.3-astra
  at: "2027-01-01T00:26:00Z"
tags: [afakt, workflows, architecture]
sidebar: {label: Concurrency, order: 11}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Concurrency

Run the [repair graph](abstract-syntax.md) for ten pull requests. The collection step contains one body in the definition. Each item gets a separate [scope instance](configuration.md#identify-a-visit). In this proposal each item can make three repairs. One difficult patch can't spend another item's budget.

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

Choose a result and account for unfinished work separately. The parent might select a winner before the losing reviewer releases the workspace. Can the owner return before [cleanup](failure-and-cancellation.md#what-remains-after-a-stop) finishes? Who inherits the outstanding work?

Try expressing a race as a completion policy on a parallel step before introducing a separate step kind. If a custom predicate can inspect partial results, can the checker establish whether it can still become true?
