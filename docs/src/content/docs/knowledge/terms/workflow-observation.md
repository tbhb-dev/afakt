---
type: Term
title: workflow observation
x-afakt-id: 01mb6ndyfpeg0856w0mw45f0p2
description: A fact about a workflow instance that a specified observer can distinguish from outside the interpreter.
x-afakt-term-status: draft
tags: [workflows]
generated:
  by: codex/gpt-6.3-astra
  at: "2026-12-31T18:22:39Z"
updated: "2026-12-31"
---

A caller might see only the final answer. An operator might also see which branch produced it. A [comparison of two runs](../engineering/architecture/workflow-engine/conformance.md) needs to say whose observations count. If a reply never arrives, neither observer can infer from silence whether a requested [effect](workflow-effect.md) took place.
