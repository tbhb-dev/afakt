---
type: RFC Page
title: The path of harness telemetry
description: Each hop from Claude Code or Codex to the operator's collector, with the program that listens and the proof of the sender.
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

![In the workload guest, Claude Code and Codex send logs, traces, and metrics over OTLP and HTTP to the guest agent. From there, the guest-proxy connection takes them to the workload proxy on the worker's computer, which sends each export over the proxy-server connection to the afakt server. With the instance and launch from its database, the server filters the records and sends them with the OpenTelemetry Protocol (OTLP) over gRPC to the operator's collector. Model requests take the same first two hops, and go from the server to the Internet.](./path.d2)

Logs, traces, and metrics of Claude Code and Codex all take this path. The request's address ends in `/v1/logs`, `/v1/traces`, or `/v1/metrics`.

## The hops

| Hop | Who listens | Connection | What proves the sender |
| --- | --- | --- | --- |
| Harness to guest agent | The guest agent, which [captures](../../engineering/architecture/workloads/network-egress.md#capture-in-the-guest) the connection to `otel.afakt.internal:443` | Inside the virtual machine. The harness's Transport Layer Security (TLS) ends at the proxy, with a certificate of the workload's own authority | Nothing. Any program in the workload can send |
| Guest agent to proxy | `afakt-workload-proxy` | The guest-proxy connection, HTTP/2 over TLS 1.3 on a virtual socket | The keys of this boot. One proxy serves one instance |
| Proxy to server | `afakt-server` | The [proxy-server connection](../../terms/proxy-server-connection.md) | First version: only the server's user can open its Unix socket. The proxy states the workload's ID, as it does for a model request. Later: a token for the audience `telemetry` |
| Server to collector | The operator's collector | OTLP over gRPC, to the URL in `OTEL_EXPORTER_OTLP_ENDPOINT` of the server. `https` encrypts it | The headers in `OTEL_EXPORTER_OTLP_HEADERS`, as for the server's own telemetry |

**afakt doesn't open a new port.** A program on the worker or in the server never listens for a harness.

**Linux, macOS, and Windows are the same here.** The guest runs Linux on each, and model requests already use both connections. Telemetry doesn't need code in a driver. A worker on another computer sends telemetry as soon as it can send model requests.

## The proxy

1. It ends TLS for `otel.afakt.internal` as it does for `llm.afakt.internal`.
2. It accepts `POST /v1/logs`, `/v1/traces`, and `/v1/metrics` with a protobuf body. Other requests get a refusal.
3. It reads the body under the [limits](limits.md) and puts it in a queue in memory.
4. **Then it answers the harness at once.**
5. Later, it sends each export to the server as `POST /v1/telemetry/{signal}`, without reading it.

The proxy doesn't parse OTLP, and doesn't add to what the workload says. A guest that takes it over can send false records for its own workload, as it can without taking it over. In the first version it can also state another workload's ID, as it can for a model request today.

After the guest stops, the proxy gets up to 5 seconds to send what's in its queue. The supervisor waits for that.

## The server

1. It finds the instance and its launch in its own records, as the gateway does for a model request. A launch that has ended still counts, for what arrives late.
2. It parses the export and discards fields that its protobuf types don't know.
3. It [filters and stamps](identity-and-content.md) the records.
4. It puts them in a queue for the collector.
5. Then it answers the proxy. A request never waits for the collector.

Without a collector's URL, the server discards the records and counts them.

## Rejected ways

| Way | Why not |
| --- | --- |
| An address on the worker, as [observability](../../engineering/architecture/observability/index.md#the-path-from-each-source) proposes today | In the [workload design](../0019-workload-trust-boundary/processes.md#who-does-what), a guest's data doesn't pass through the worker or the supervisor. The address would be a new listener on each host, which also has to learn which workload sends |
| The proxy or the worker sends to the collector | A hostile guest attacks the proxy, which for that reason can't be the program that says which workload sent. Each worker would need the collector's address, and perhaps its token. The proxy would also parse OTLP and link more packages |
| Through the supervisor-proxy pipe | The supervisor reads nothing from the guest, and [limits what the proxy can make it write](../../engineering/architecture/workloads/vm-hardening.md#supervisor). One export of Codex was over 200 KiB in a trial |
| A collector linked into the server, in the first version | [It adds about 18 MB, and its latest version conflicts with a library of the built-in Temporal](../../engineering/architecture/observability/index.md#choices-that-are-open). The identity and content rules would still be afakt's code. When a collector comes, it takes the place of the relay's sender, and the sender goes in the same change |

## Beside the model route

A model request and an export share the guest's capture, the guest-proxy connection, the proxy's TLS, and the proxy-server connection. Their names, routes, audiences, and limits differ. An export doesn't have a credential in it, and the model route doesn't change. afakt doesn't set `TRACEPARENT` for a harness, because [Codex would send afakt's trace ID to its provider](trials.md#model-requests).
