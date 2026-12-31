---
type: Term
title: workflow transition
x-afakt-id: 01mb6ndyfpe7wrvnws6292zb1c
description: One move from one state of a workflow instance to another under the rules of the language.
x-afakt-term-status: draft
tags: [workflows]
generated:
  by: codex/gpt-6.3-astra
  at: "2026-12-31T18:22:39Z"
updated: "2026-12-31"
---

Consider a [step](workflow-step.md) that waits for a reply. Starting the wait and accepting a reply can be separate moves. The [rules for execution](../engineering/architecture/workflow-engine/dynamic-semantics.md) determine which moves the interpreter may make from each state.
