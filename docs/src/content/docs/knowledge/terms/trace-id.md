---
type: Term
title: trace ID
x-afakt-id: 01majw4zy2f24atr4bx4yeyr6p
description: The identifier joining telemetry for one request.
x-afakt-term-status: approved
tags: [events]
sources:
  - resource: https://www.w3.org/TR/trace-context/
    title: W3C Trace Context
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-24T01:55:16Z"
updated: "2026-12-24"
---

afakt plans to follow [W3C Trace Context](https://www.w3.org/TR/trace-context/), join a request's records, spans, logs, and errors with this ID, and return it as `Afakt-Trace-Id`. The database has a column for it on command records, and nothing fills the column or sends the header yet. The [cross-cutting concepts](../engineering/architecture/08-crosscutting-concepts.md) page has the rest under observability.
