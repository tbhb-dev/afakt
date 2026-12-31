---
type: Term
title: workflow effect
x-afakt-id: 01mb6ndyfpefxvch2g2phferp3
description: An interaction that a workflow requests outside the interpreter.
x-afakt-term-status: draft
tags: [workflows]
x-afakt-relations:
  distinct-from: [workflow-observation.md]
generated:
  by: codex/gpt-6.3-astra
  at: "2026-12-31T18:22:39Z"
updated: "2026-12-31"
---

A request to write a record is an [effect](../engineering/architecture/workflow-engine/effects.md). The service might perform the write even if its reply never arrives. A [workflow observation](workflow-observation.md) can show that the workflow sent the request without proving that the write succeeded.
