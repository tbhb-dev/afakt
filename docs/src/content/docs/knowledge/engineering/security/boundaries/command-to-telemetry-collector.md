---
type: Trust Boundary
title: "afakt to the telemetry collector (TB11)"
sidebar:
  order: 11
description: "What goes to a collector that the user chose: image registry calls, server and worker requests, agent launches, and logs."
tags: [afakt, security, threat-model]
status: draft
updated: "2027-01-01"
x-afakt-id: 01map2p80heaz8q4zfq2sp4wpf
x-afakt-label: TB11
x-afakt-relations:
  goes-from:
    - ../zones/user-account.md
  goes-to:
    - ../zones/telemetry-collector.md
  protected-by:
    - ../controls/telemetry-off-by-default.md
---

# afakt to the telemetry collector (TB11)

From [Z3](../zones/user-account.md) to [Z8](../zones/telemetry-collector.md).

## Attack surface

| Entry point | Data |
| --- | --- |
| Records of calls to an image registry, from local `create` and `run` | The host name of the registry and its port, also of a private one. The operation, the number of tries, and the times. The result, with the kind of failure. The version of `afakt` |
| Durations of these calls, when the command ends | Each with its operation and result. For a failed call, that includes the name of the fault, as in its record |
| Log records of `afakt-server-next` and `afakt-worker-next` | The message, level, time, and values of each log line, such as a workload's ID, an address, a path on the computer, and the text of an error. Also the trace and span IDs, the program's name and version, and the environment's name |
| The `model request` line, which is one of these log records | The path for the provider that the guest wrote, without its query, at most 300 characters. With status 500 or above, it can also have a cause. For a provider that gave no answer, that's a refused certificate or address, or a network error, which can name addresses. For a secret that afakt couldn't get, it's that failure, which can quote the database or the secret store |
| Spans and durations of the requests that `afakt-server-next` and `afakt-worker-next` receive | The method, the route's pattern, the status, `error.type`, the times, and the trace and span IDs. With a valid `traceparent`, the caller's trace ID and parent span ID go out with the server's span. The program's name and version, and what `OTEL_RESOURCE_ATTRIBUTES` holds. [How afakt records telemetry](../../architecture/observability/instrumentation.md#requests-of-the-server-and-worker) says what they leave out |
| Spans and log lines of [each agent launch](../../architecture/observability/instrumentation.md#agent-launches) | The launch's ID, the harness, the effort, and the repository's host. Completion can add the workload and worker IDs, the outcome, the exit status, and `error.type` |
| OpenTelemetry's own variables | What the user puts into them, such as a token for the collector |

Local `create` and `run`, the server, and the worker send all this only with `OTEL_EXPORTER_OTLP_ENDPOINT` in their environment. What `afakt` itself adds to a record of a call doesn't include the name of the image, the workload's ID, its command, or the text of an error. The guest can't add anything to such a record, because `afakt` makes all these calls before the guest starts. Neither is true of a log record.

A copy of each launch's trace context also stays on the computer. It's the W3C `traceparent` of the launch's first span, in the `agent_launches` table of the server's database, with the trace and span IDs and nothing of the request. With it, the server puts the launch's result in the same trace.

## What protects it

Without an address, nothing sends records. Each record of a call has a fixed set of fields ([C13](../controls/telemetry-off-by-default.md)).

With an `http://` address, records and the headers for the collector go unencrypted, so use it only for loopback or a network that encrypts by itself. Use `https://` for everything else ([R5](../threats/telemetry-read-by-others.md)).

The server has [a variable of its own](../../../../manual/reference/commands/afakt/afakt-server-start.1.md#environment) for the traces of Temporal, which this model doesn't cover.
