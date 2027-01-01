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

afakt follows [W3C Trace Context](https://www.w3.org/TR/trace-context/). This ID joins a request's records, spans, logs, and errors. The HTTP servers of `afakt-server-next` and `afakt-worker-next` log it when a request ends, and return it as `Afakt-Trace-Id`. When a caller sends a valid `traceparent`, the ID comes from there. Without one, each request gets a new ID, even if no collector exists.

Some answers don't have the header:

- A model provider's answer. The gateway passes it on with the provider's headers and no others.
- Anything from the web UI's listener or the GitHub webhook listener, because neither records requests this way.

A problem document from a server that records the request has that request's ID as `traceID`, and so does the log line for a failure of the server. Some refusals still make their own `traceID`. They're the refusals of a worker's join and of a supervisor's request about an instance. The refusal to remove a worker that has workloads is one more. A problem document from the web UI's listener also has an ID of its own.

Spans and duration metrics aren't wired into the server and worker programs yet. Workflows, workers, and workloads don't get the trace yet. For the rest, see observability in the [cross-cutting concepts](../engineering/architecture/08-crosscutting-concepts.md).
