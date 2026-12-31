---
type: Term
title: workflow engine
x-afakt-id: 01mb6ndyfpfp4s7pcv3wjrznh3
description: The part of afakt that interprets workflow definitions and coordinates the work they request.
x-afakt-term-status: draft
tags: [workflows]
generated:
  by: codex/gpt-6.3-astra
  at: "2026-12-31T18:22:39Z"
updated: "2026-12-31"
---

The [solution strategy](../engineering/architecture/04-solution-strategy.md#technology-choices) calls Temporal the workflow engine for afakt. In the [proposed module](../engineering/architecture/workflow-engine/execution-model.md), the term refers to the interpreter and its runtime on top of Temporal. A [system workflow](system-workflow.md) can use Temporal without using the module.
