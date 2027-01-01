---
type: Term
title: workflow transition
x-afakt-id: 01mb6ndyfpe7wrvnws6292zb1c
description: A change in the state of a workflow instance that the rules of the language allow.
x-afakt-term-status: draft
tags: [workflows]
generated:
  by: codex/gpt-6.3-astra
  at: "2027-01-01T03:17:18Z"
updated: "2026-12-31"
---

Consider a [step](workflow-step.md) that waits for a reply. Starting the wait and accepting a reply can be separate transitions. The [rules for execution](../engineering/architecture/workflow-engine/dynamic-semantics.mdx) determine which transitions the interpreter may take from each state.
