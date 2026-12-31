---
type: Term
title: Temporal Workflow Execution
x-afakt-id: 01mb6ndyfpey2tpwb66hka3xk7
description: A durable execution of a Temporal Workflow Definition.
x-afakt-term-status: draft
tags: [workflows]
x-afakt-relations:
  distinct-from: [temporal-workflow-definition.md]
sources:
  - resource: https://docs.temporal.io/workflow-execution
    title: Temporal Workflow Execution
  - resource: https://docs.temporal.io/workflow-execution/continue-as-new
    title: Temporal Continue-As-New
generated:
  by: codex/gpt-6.3-astra
  at: "2026-12-31T18:22:39Z"
updated: "2026-12-31"
---

A [Temporal Workflow Definition](temporal-workflow-definition.md) supplies the code for each execution of that type. Temporal assigns a Run ID to each execution. With Continue-As-New, the next execution has the same Workflow ID and a new Run ID. A change of Run ID alone doesn't say whether afakt started a new [workflow instance](workflow-instance.md).
