---
type: Term
title: workflow step
x-afakt-id: 01mb6ndyfpfrfscr5178e44nmp
description: A unit of work or control that an author specifies in a workflow definition.
x-afakt-term-status: draft
tags: [workflows]
x-afakt-relations:
  distinct-from: [workflow-transition.md, temporal-activity.md]
generated:
  by: codex/gpt-6.3-astra
  at: "2026-12-31T18:22:39Z"
updated: "2026-12-31"
---

A loop can visit the same step more than once. On each visit, the interpreter might take more than one of the allowed [transitions](workflow-transition.md). For example, a step that requests a check can start a [Temporal Activity](temporal-activity.md) and wait for its result. A choice between two paths can happen without an activity.
