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
updated: "2027-01-01"
---

afakt follows [W3C Trace Context](https://www.w3.org/TR/trace-context/). The ID joins a request's records, spans, logs, and errors. `afakt-server-next` and `afakt-worker-next` return it as `Afakt-Trace-Id` on every answer of their HTTP servers, and as the `traceID` of an error. A request's span and log lines have the same ID. A valid `traceparent` of the caller sets it. Otherwise each request gets a new one, with or without a collector. The web UI's own listener doesn't send it yet, and afakt doesn't yet pass the trace on to workflows, workers, or workloads. The [cross-cutting concepts](../engineering/architecture/08-crosscutting-concepts.md) page has the rest under observability.
