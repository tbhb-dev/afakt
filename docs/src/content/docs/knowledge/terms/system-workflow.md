---
type: Term
title: system workflow
x-afakt-id: 01mb6ndyfpfrgtt4mxv7qn9z41
description: A workflow that provides a service of afakt through its own code on Temporal, without the interpreter.
x-afakt-term-status: draft
tags: [workflows]
x-afakt-relations:
  distinct-from: [interpreted-workflow.md]
generated:
  by: codex/gpt-6.3-astra
  at: "2026-12-31T18:22:39Z"
updated: "2026-12-31"
---

The [agent dispatcher](agent-dispatcher.md) and the [Workload workflow](workload-workflow.md) are examples in the proposed design. Their code determines how to handle a launch or a workload. An [interpreted workflow](interpreted-workflow.md) can use those services without supplying the steps that provide them.
