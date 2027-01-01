---
type: RFC Page
title: Limits and failure
description: The size, rate, and series limits of harness telemetry, what's dropped first, what's counted, and what's lost when the collector, the server, or a run fails.
x-afakt-id: 01mb8fgmdkefbs2fy7ntekmrfp
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2027-01-01T11:30:00Z"
x-afakt-relations: {part-of: [index.md]}
tags: [observability, workloads, security]
sidebar: {label: Limits and failure, order: 4}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Limits and failure

## Limits

The numbers are proposals. They start from the [sizes of a short run](harness-settings.md#signals), and nobody has measured a long one.

| Where | Limit |
| --- | --- |
| Proxy: one export | 4 MiB, without compression, which Claude Code and Codex didn't use in the trials. A limit of 64 KiB would drop Codex's traces |
| Proxy: connections to the name | 4 at once, apart from the [64 of the workload](../../engineering/architecture/workloads/network-egress.md#limits), so that telemetry can't take them all |
| Proxy: time to read one request | 10 seconds |
| Proxy: rate of each instance | 1 MiB and 50 requests a second, with 16 MiB at once |
| Proxy: queue | 16 MiB in memory |
| Server: one export | 10,000 records, spans, or points, 128 attributes on each, 4 levels of nesting, and keys of 128 bytes |
| Server: strings | 1 KiB, or 64 KiB with `include` |
| Server: queue to the collector | 64 MiB, and 8 MiB of one instance, without a file on disk |
| Server: metric series | [3,000, and 500 new ones of one instance](identity-and-content.md#labels-and-series) |

**Spans go first, then logs, and metrics last.** A queue takes spans only while it's less than half full, and logs while it's less than three quarters full. Harness telemetry has queues of its own, so it never takes the place of afakt's telemetry.

**The harness doesn't learn about a drop.** It gets success, or an error that the OpenTelemetry Protocol (OTLP) doesn't retry. Dropping never stops or slows the harness.

## What's counted

| Metric | Counts |
| --- | --- |
| `afakt.telemetry.workload.rejected` | What a limit or a rule refused, with `afakt.telemetry.reject_reason`: `size`, `rate`, `invalid`, `fields`, or `series` |
| `afakt.telemetry.dropped` | What the queues dropped, and what the collector didn't take |

The proxy doesn't have metrics of its own. It sends its counts with its next request to the server. Redacted secrets have their own count.

## A slow or absent collector

**A slow collector doesn't slow the harness.** The proxy answers before it sends anything to the server, and the server before it sends anything to the collector. This matters, because Codex waited 35 seconds at its end on an address that never answered, and Claude Code about 2 seconds. A refused connection didn't cost either of them any time.

The server sends each batch with a limit of 10 seconds. At the first failure, it writes one warning and reports [`telemetry-lost`](../../engineering/faults/telemetry-lost.md). It also counts what it loses. A workload's requests don't wait for any of this.

## What's lost

| When | Lost |
| --- | --- |
| Claude Code ends by itself, or Codex ends with success | Nothing. Each sends what's left as it ends, and the proxy keeps it on the host until it's sent |
| A `codex exec` run that fails | Its log events and metrics. Codex [ends the process](https://github.com/openai/codex/blob/cc8ab2ea5654c15673ca3095fee461c88429a0c3/codex-rs/exec/src/lib.rs#L1867-L1869) without sending them. In the trial, only traces arrived |
| A run that's killed, such as at its time limit | What the harness hadn't sent. Claude Code sends logs every 5 seconds and metrics every 60 [by default](https://code.claude.com/docs/en/monitoring-usage#common-configuration-variables) |
| The guest's session ends, or afakt quarantines the workload | What the harness hasn't sent. The proxy doesn't take anything new, and sends its queue |
| The server is away | Nothing until the proxy's queue is full. Then the newest |
| The server restarts | What's in its queue, and the running totals of the metrics |
| The collector is away | What doesn't fit the server's queue |

The launch's record, the model requests, and the audit records don't depend on this telemetry.
