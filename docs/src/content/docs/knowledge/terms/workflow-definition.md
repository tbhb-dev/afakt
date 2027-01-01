---
type: Term
title: workflow definition
x-afakt-id: 01mb6ndyfpfykrkc9zps8v89mf
description: The program that an author supplies to the workflow engine to describe an interpreted workflow.
x-afakt-term-status: draft
tags: [workflows]
x-afakt-relations:
  distinct-from: [workflow-instance.md, temporal-workflow-definition.md]
generated:
  by: codex/gpt-6.3-astra
  at: "2026-12-31T18:22:39Z"
updated: "2026-12-31"
---

A caller can reuse one definition across [workflow instances](workflow-instance.md). In the [proposed design](../engineering/architecture/workflow-engine/abstract-syntax.mdx), the program supplies the steps. The [Temporal Workflow Definition](temporal-workflow-definition.md) supplies the code that runs the interpreter.
