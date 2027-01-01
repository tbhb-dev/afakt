---
type: RFC Page
title: Telemetry path in a workload
description: Explains exporter settings, the launcher, and delivery to the shared intake.
x-afakt-id: 01mb9ar7qpez0aq719m38rq1fj
generated:
  by: codex/gpt-6.2-sol
  at: "2027-01-01T19:12:00Z"
x-afakt-relations: {part-of: [index.md]}
sidebar: {label: Workload path, order: 2}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Telemetry path in a workload

![The launch starts agy in the guest. agy and the later launcher send logs and spans through the guest agent and workload proxy to the server intake, which filters exports and sets identity. The gateway forwards agy's model calls and emits model-use data through the server. The supervisor reports workload termination through the control path.](./path.d2)

## Enablement

For print and Agent Client Protocol (ACP) runs in the agents image, set `ANTIGRAVITY_OTEL_EXPORTER_OTLP_ENDPOINT=https://otel.afakt.internal` and `ANTIGRAVITY_OTEL_EXPORTER_OTLP_PROTOCOL=http/protobuf` in the launch environment. Extend the shared telemetry token and workload certificate trust to agy launches. Both signals take the RFC 0033 path.

The trial needed only the endpoint to start export. The off switch suppressed export, and agy refused gRPC.

In the endpoint-only and export-off captures, the two print model requests and three ACP requests (including a checkpoint) matched in method, host, route, captured header names and values, and JSON field paths. Neither capture had `traceparent`, `tracestate` or `baggage`. The stand-in provider decoded the bodies and omitted credential headers from its capture. Byte equality and behavior with a real provider remain unverified. Repeat the comparison for the production launch settings before enabling export, and keep export off if it changes model traffic.

Shell tools inherited the exporter variables. A command can read or change its own copy, send its own exports, or, within workload egress rules, direct its exports elsewhere. A task that controls the guest can suppress or forge its telemetry. The endpoint is a guest address, with the server's collector credential and the proxy's telemetry token outside the guest.

Use the [RFC 0033 content rules][content]. Add agy's observed keys and types to the same lists. Drop known prompt and tool content unless the profile includes it, apply the shared body removal, and pass unknown attributes and error text through the shared secret filter and size bounds. Unknown fields and error text can contain content the filter misses. Treat all guest exports as claims and never start a recovery from them.

## The launcher

Add the same launcher to both afakt-managed agy entry points after native export works. It starts the vendor binary in the guest and passes stdin, stdout, and stderr through byte for byte. A separate reader with bounded memory inspects print results or both directions of ACP and emits typed observations. Raw streams stay out of storage. If a message exceeds the reader's limit or the observation queue fills, drop the diagnostic and keep forwarding bytes.

Forward signals to the child and reap it. Report its wait status and return the same exit code or signal. If the launcher stops first, the supervisor uses workload lifecycle controls to tear down the process tree and record the workload's termination. The supervisor sees the workload's status. Tool and turn outcomes come from the streams. Bound the time spent sending exports and return the agy result even if sending fails. In the trial, the launcher preserved bytes and reported child crashes. Killing the launcher lost its last span.

## Delivery

Reuse the workload proxy on the worker. It acknowledges after queueing in memory and may drain the queue after guest exit under the shared limit. When the server takes a batch, it queues it in memory before acknowledging to the proxy.

A blocked path, full queue, crash, or failed collector send can lose data. Count observable drops. Workload termination still arrives on the supervisor's control path. If agy crashes, any records left in agy's memory may disappear.

Local staging kept the trial's exports through a simulated outage. It still needs replay protection. A second store on the worker would also hold raw exports before secret filtering and would need a way to send after instance expiry. For the first release, use the shared queue and its drain limit. Revisit durability in RFC 0033 using queue-loss measurements.

When the proxy misses an acknowledgment, it may retry. Propose a shared intake change before enabling agy. The server gives each authenticated proxy an admission epoch for that server process. The proxy sends one batch at a time, with an increasing sequence number scoped to the epoch and instance, and keeps the same number when retrying. The server atomically admits the batch and advances the accepted sequence. A repeat receives an acknowledgment without another enqueue. Keep the accepted sequence while the epoch is valid, including across token renewal. A restarted server refuses an old epoch. Drop the ambiguous batch, count the loss, and start the new epoch with the next unsent batch. This trades crash loss for replay protection without adding a store. The relay still sends each admitted batch once.

[content]: https://github.com/tbhb-dev/afakt/blob/ce8ec0f08dde378051510192a4011d1fc952b883/docs/src/content/docs/knowledge/rfcs/0033-harness-telemetry/identity-and-content.md
