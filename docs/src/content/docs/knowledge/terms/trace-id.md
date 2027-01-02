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

Each model request from the workload proxy starts a fresh trace. The proxy logs the ID and sends the trace context to the server.

Some answers don't have the header:

- A model provider's answer. The gateway passes it on with the provider's headers and no others.
- Anything from the web UI's listener or the GitHub webhook listener, because neither records requests this way.

A problem document from a server that records the request has that request's ID as `traceID`, and so does the log line for a failure of the server. A problem document from the web UI's listener has an ID of its own.

If a person has set up a collector, the [span of each request](../engineering/architecture/observability/instrumentation.md#requests-of-the-server-and-worker) goes there under this ID. afakt doesn't pass the trace on to workflows or workloads yet, and a worker starts a new one for each request that it sends to the server. For the rest, see observability in the [cross-cutting concepts](../engineering/architecture/08-crosscutting-concepts.md).
