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

afakt follows [W3C Trace Context](https://www.w3.org/TR/trace-context/). This ID joins a request's records, spans, logs, and errors. `afakt-server-next` and `afakt-worker-next` return it as `Afakt-Trace-Id` on each answer of their HTTP servers, and log it when a request ends. When a caller sends a valid `traceparent`, the ID comes from there. Without one, each request gets a new ID, even if no collector exists.

Spans and duration metrics aren't wired into the server and worker programs yet, and problem documents still make their own `traceID`. Workflows, workers, and workloads don't get the trace yet, and the web UI's own listener doesn't send the header. For the rest, see observability in the [cross-cutting concepts](../engineering/architecture/08-crosscutting-concepts.md).
