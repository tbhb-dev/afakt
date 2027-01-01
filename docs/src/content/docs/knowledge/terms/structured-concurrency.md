---
type: Term
title: structured concurrency
x-afakt-id: 01mb7c6qmhekgb22q50d1j2emw
description: A way to organize concurrent work so each child task finishes within the lifetime of its enclosing scope.
x-afakt-term-status: draft
tags: [workflows]
generated:
  by: codex/gpt-6.3-astra
  at: "2027-01-01T01:00:39Z"
---

Suppose a parent task starts two checks in a scope. If the first fails, the parent can request cancellation of the second but must wait for that check to finish before leaving the scope.

Some languages let a programmer start tasks inside a scope and wait for them by handle. The [workflow language](../engineering/architecture/workflow-engine/concurrency.md) restricts how an author can start concurrent branches.
