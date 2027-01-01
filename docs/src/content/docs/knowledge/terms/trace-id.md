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
- An answer of the web UI's listener or the GitHub webhook listener. These two listeners don't record requests this way.

A problem document from a server that records the request has that request's ID as `traceID`, and so does the log line for a failure of the server. Some refusals still make their own `traceID`: a worker's refusal to join a server, a refusal of a supervisor's request about an instance, and a refusal to remove a worker that still has workloads. A problem document from the web UI's listener also has an ID of its own.

Spans and duration metrics aren't wired into the server and worker programs yet. Workflows, workers, and workloads don't get the trace yet. For the rest, see observability in the [cross-cutting concepts](../engineering/architecture/08-crosscutting-concepts.md).
