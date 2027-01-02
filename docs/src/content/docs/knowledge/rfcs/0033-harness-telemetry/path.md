---
type: RFC Page
title: The path of harness telemetry
description: Each hop from Claude Code, Codex, or agy to the operator's collector, with the program that listens and the proof of the sender.
x-afakt-id: 01mb8fgmdkefbs2fy7ncsv34mp
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2027-01-01T11:30:00Z"
x-afakt-relations: {part-of: [index.md]}
tags: [observability, workloads, security]
sidebar: {label: The path, order: 1}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# The path of harness telemetry

![Harness exports flow through the guest agent and workload proxy to the server, which filters them before sending them to the operator's collector. The proxy and server use a separate route and token audience for telemetry and model requests.](./path.d2)

## Route and credentials

The agents image and launch settings point the native exporters at `https://otel.afakt.internal` over HTTP with uncompressed protobuf. Exports use OpenTelemetry Protocol (OTLP). Inside the workload, the guest agent captures traffic to that name on port 443 and uses the existing guest-proxy connection. On the worker, the proxy terminates Transport Layer Security (TLS) with a certificate from the workload's authority. This guest path serves Linux, macOS, and Windows without a new listener on each worker. Any guest process can send to the endpoint. The instance token proves the sender's identity to the server.

The proxy listens for `POST /v1/logs`, `/v1/traces`, and `/v1/metrics`. After queuing each body and answering the harness, the proxy forwards the raw export to `POST /v1/telemetry/{signal}` on the workload API. For that hop the supervisor supplies a token for the `telemetry` audience, with the claims and lifetime of the `llm` token. Both stay outside the guest. From the first version the server checks that token and refuses it for ended or quarantined instances. [RFC 0023 token checks](../0023-spiffe-identities/tokens-and-routes.md#checks-of-a-token)

At intake the server filters and queues accepted records before acknowledging them. It sends them by OTLP over gRPC to its configured `OTEL_EXPORTER_OTLP_ENDPOINT`, with `OTEL_EXPORTER_OTLP_HEADERS`. Both settings belong to the server configuration. Exports have their own queues, apart from model requests, the control connection, and afakt's own telemetry. A linked collector would replace the relay's sender and still use afakt's filter. The footprint spike estimated about 18 MB for the collector, and its latest version conflicted with an embedded Temporal dependency. [Collector trade-offs](../../engineering/architecture/observability/index.md#choices-that-are-open)

## Exporter settings

Claude Code's managed settings pin the endpoint, enable beta traces, and keep metrics as deltas. afakt pins Codex's log and metric destinations. It disables the trace exporter. A user can override the content switches or make Codex send cumulative metric points, which the server refuses. afakt leaves its trace context out of the harness environment. If the user opts in to Claude Code propagation, the trace ID belongs to Claude Code or comes from the user's own setting. On the model route, the gateway forwards the harness's headers unchanged.

agy uses its native exporter with the `ANTIGRAVITY_OTEL_EXPORTER_OTLP_ENDPOINT` and `ANTIGRAVITY_OTEL_EXPORTER_OTLP_PROTOCOL` launch variables in print and Agent Client Protocol (ACP) modes. Because vendor documentation omits these variables, the [trial](../../engineering/architecture/observability/harness-telemetry-trials.md#agy) checked them with agy 1.6.4.

## Limits and failure

These proposed limits apply to all three harnesses and use measurements from short runs. A 64 KiB cap would have rejected a Codex export of about 150 KiB.

| Scope | Proposed bound |
| --- | --- |
| Proxy per instance | Four connections, 4 MiB per body, 10 seconds to read it, 1 MiB and 50 requests per second with a 16 MiB burst. A 16 MiB queue and two exports in flight. |
| Server admission | Up to 2 exports per instance and 8 in total. 4 MiB and 10 seconds per body. Count the wire data before parsing. |
| Export structure | 10,000 records, spans, or points. Up to 128 attributes each and 100,000 total. Nesting depth of 4 and keys of up to 128 bytes. |
| Collector queue | 64 MiB total and 8 MiB per instance. No disk queue. |

The server refuses an entire export over a parse limit. Counting before parsing bounds allocation from densely packed records. Slow bodies can still occupy admission slots for ten seconds. As queues fill, server debug logs stop at one quarter, traces at half, other logs at three quarters, and metrics at full capacity. The proxy only uses the signal and drops the newest excess export.

Recovery ignores this data.

### Delivery and shutdown

Missing or expired tokens prompt renewal through the supervisor. Transient failures retry at the proxy with backoff from one to 30 seconds and honor a longer `Retry-After`. The server drops and counts failed collector sends after one attempt of up to ten seconds. A missing collector address also causes counted drops. Counters track rejections, filter matches, unknown names, and drops by bounded labels. A failed collector send produces a warning and a `telemetry-lost` fault. A launch with no received exports gets a warning. The proxy sends its counts with its next export.

When an egress block starts, the proxy stops taking new exports and can send what it already accepted. When the guest session ends, the proxy has up to five seconds to drain before the instance ends. Quarantine or abrupt termination can lose the proxy queue. On a clean stop the server allows up to five seconds to drain. On a crash it loses the queue. A harness failure can discard unsent exports. Launch records, model requests, and audit records are independent of telemetry delivery.
