---
type: Term
title: workflow authoring format
x-afakt-id: 01mb75njmtesqtnc52zs9yv0n7
description: The notation people and agents use to write and edit the source of a workflow definition.
x-afakt-term-status: draft
tags: [workflows]
generated:
  by: codex/gpt-6.3-astra
  at: "2026-12-31T23:06:32Z"
---

The [workflow engine design](../engineering/architecture/workflow-engine/concrete-syntax.md) uses JSON with comments for authoring. Tools can exchange the same [workflow definition](workflow-definition.md) as JSON. A comment can explain why a wait lasts 30 minutes without becoming part of the program.
