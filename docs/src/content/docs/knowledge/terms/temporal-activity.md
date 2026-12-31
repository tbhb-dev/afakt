---
type: Term
title: Temporal Activity
x-afakt-id: 01mb6ndyfpemq9w0fgct4pnndg
description: An operation that a Temporal worker performs outside the workflow code, for example to call a service.
x-afakt-term-status: draft
tags: [workflows]
sources:
  - resource: https://docs.temporal.io/activity-definition
    title: Temporal Activity Definition
generated:
  by: codex/gpt-6.3-astra
  at: "2026-12-31T18:22:39Z"
updated: "2026-12-31"
---

A [workflow step](workflow-step.md) can request an activity. Temporal may try that activity more than once. A retry can repeat the call without a second visit to the step. See [faults in workflows](../engineering/architecture/fdir/workflows.md).
