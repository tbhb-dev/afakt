---
type: Term
title: interpreted workflow
x-afakt-id: 01mb6ndyfpe8janac3c3cn0cnh
description: A workflow whose behavior the interpreter determines by evaluating a workflow definition.
x-afakt-term-status: draft
tags: [workflows]
generated:
  by: codex/gpt-6.3-astra
  at: "2026-12-31T18:22:39Z"
updated: "2026-12-31"
---

An agent could write a [definition](workflow-definition.md) that starts a check and waits for its result. The same [engine](workflow-engine.md) could run a different definition that requests a repair on failure. Both could run on Temporal. A [system workflow](system-workflow.md) can run there too.
