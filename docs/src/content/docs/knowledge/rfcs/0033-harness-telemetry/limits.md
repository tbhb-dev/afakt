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
| Proxy: one export | 4 MiB, without compression, which Claude Code and Codex didn't use in the trials. A limit of 64 KiB would drop Codex's metrics |
| Proxy: connections to the name | 4 at once, apart from the [64 of the workload](../../engineering/architecture/workloads/network-egress.md#limits), so that telemetry can't take them all |
| Proxy: time to read one request | 10 seconds |
| Proxy: rate of each instance | 1 MiB and 50 requests a second, with 16 MiB at once |
| Proxy: queue | 16 MiB in memory |
| Server: one export | 4 MiB, which the server checks itself, and 10 seconds for its body to arrive |
| Server: content of one export | 10,000 records, spans, or points, 128 attributes on each, 100,000 attributes in all, 4 levels of nesting, and keys of 128 bytes |
| Server: exports parsed at once | 2 of one instance, and 8 in all |
| Server: strings | 1 KiB, or 64 KiB with `include` |
| Server: queue to the collector | 64 MiB, and 8 MiB of one instance, without a file on disk |
| Server: metric series | [3,000, and 500 new ones of one instance](identity-and-content.md#labels-and-series) |

## Counting before parsing

**A limit that's checked on parsed data is too late.** An empty record is about 2 bytes on the wire and about 200 bytes in Go's memory. One export of 4 MiB can have about 2 million of them, which is about 400 MiB in the server that everyone shares. These figures come from arithmetic, and no trial measured them.

1. **The server takes one of the places for parsing before it reads the body.** Without a free one, it answers 429 at once. The proxy keeps the export in its queue and sends it again (proposed). Because the server takes a place before the body arrives, for up to 10 seconds, four workloads that somebody has taken over can hold all 8 places with slow bodies. The others then get 429 and send again, an acceptable cost because it only delays telemetry unless it lasts until their queues fill.
2. **It reads at most 4 MiB.** The proxy's limit doesn't count here, because a guest may have taken the proxy over.
3. **It walks the wire format with [`protowire`](https://pkg.go.dev/google.golang.org/protobuf/encoding/protowire),** without building a record. It counts records, attributes, and nesting.
4. **Over a limit, it refuses the whole export,** and parses nothing.

**Whatever costs memory counts** (proposed). A resource, scope, event, or link counts as a record. An element of an array or a map counts as an attribute.

## What goes first

**Each order of dropping is on one page.** The [draft RFC on afakt's own telemetry](https://github.com/tbhb-dev/afakt/pull/3466) has the order between a harness's records and afakt's, at a collector that has both. By that draft's plan, such a collector drops a harness's debug logs first, and the harness's verbose output before the server's error logs or a failed launch's spans. This page has the order within harness telemetry, in the queues of the proxy and the server. Harness telemetry has those queues to itself, so it never takes the place of afakt's telemetry.

**Harness debug logs go first, then spans, then other logs, and metrics last** (proposed). A queue takes a record or an export only while it's less full than this:

| Kind | Share of the queue |
| --- | --- |
| Logs with a severity below info | A quarter, in the server only |
| Spans | Half |
| Other logs, also those without a severity | Three quarters |
| Metrics | The whole queue |

The proxy doesn't parse an export, so it goes by signal alone. A trial showed the severities debug, info, and warn in Codex's logs, and none in Claude Code's.

**The harness doesn't learn about a drop.** It gets success, or an error that the OpenTelemetry Protocol (OTLP) doesn't retry. Dropping never stops or slows the harness.

## What's counted

| Metric | Counts |
| --- | --- |
| `afakt.telemetry.workload.rejected` | What a limit or a rule refused or removed, with an `afakt.telemetry.reject_reason` from the table below |
| `afakt.telemetry.dropped` | What the queues dropped, and what the collector didn't take |

The reasons are those of the draft RFC on afakt's own telemetry. `invalid` isn't in its list yet, so this page adds it (proposed).

| `afakt.telemetry.reject_reason` | Counts |
| --- | --- |
| `size_limit` | An export over a limit on its bytes or its content |
| `rate_limit` | An export over the proxy's rate |
| `series_limit` | A metric point of a new series over the limit |
| `untrusted_claim` | A claim that the server removed: an `afakt.` key, or a `service.name` other than the one that the server sets |
| `unknown_field` | A record, span, point, or attribute that isn't on the [harness's list](identity-and-content.md#accepted-fields), or a field that the server's protobuf types don't know |
| `invalid` | An export that isn't valid OTLP, a metric point that isn't a delta, or one with other bucket bounds |

**A normal run counts some too** (proposed), such as Codex's tool arguments, exponential histograms, and `host.name`. Only the [test with the real programs](trials.md#tests-that-the-pieces-bring) shows that a new version sends something new.

The proxy doesn't have metrics of its own. It sends its counts with its next request to the server. Redacted secrets have their own count.

## Refused and lost exports

A harness doesn't keep an export that the proxy has taken. The proxy handles a refusal (proposed):

| What happens | What the proxy does |
| --- | --- |
| It has no token for telemetry, such as when the server is away for longer than a token lasts | It keeps its queue, and asks the supervisor for a token |
| The server answers 401 | It asks for a new token and sends the export again, which it still has |
| The server answers 403 for an ended or quarantined instance | It drops its queue |
| The server refuses the export for its size or content | It drops that export. The server counted it |
| The server answers 429 or 503 | It keeps the export and sends it again |
| A new export finds the queue full, or passes the rate limit | It drops the newest, and counts it |

Over the limit of series, the server drops only the points of new series. A queue that's lost, with a proxy or a server that ends, takes its records and the proxy's unsent counts with it, and nothing counts them. The server can't count records that the proxy didn't send.

## A slow or absent collector

**A slow collector doesn't slow the harness.** The proxy answers before it sends anything to the server, and the server before it sends anything to the collector. This matters, because Codex waited 35 seconds at its end on an address that never answered, and Claude Code about 2 seconds. A refused connection didn't cost either of them any time.

The server sends each batch with a limit of 10 seconds. At the first failure, it writes one warning and reports [`telemetry-lost`](../../engineering/faults/telemetry-lost.md). It also counts what it loses. A workload's requests don't wait for any of this.

## What's lost

| When | Lost |
| --- | --- |
| Claude Code ends by itself, or Codex ends with success | Nothing on the way to the server, if it takes the proxy's queue in [the 5 seconds after the guest stops](path.md#the-proxy). Each harness sends what's left as it ends. That doesn't show that the collector got it, because the server answers before it exports |
| A `codex exec` run that fails | What Codex hadn't sent. Codex [ends the process](https://github.com/openai/codex/blob/cc8ab2ea5654c15673ca3095fee461c88429a0c3/codex-rs/exec/src/lib.rs#L1867-L1869) without sending it. In [trials](trials.md#settings-and-failure), a run that failed at once didn't send anything, and one that failed after 6 seconds sent its first log events only |
| A harness ends before it sent, such as after a crash or at its time limit | What the harness hadn't sent. Claude Code sends logs every 5 seconds and metrics every 60 [by default](https://code.claude.com/docs/en/monitoring-usage#common-configuration-variables). If the supervisor destroys the machine, the proxy's queue too, because [it ends the proxy at once](../0019-workload-trust-boundary/processes.md#isolating-a-workload) |
| The guest's session ends | What the harness hasn't sent. The proxy doesn't take anything new, and sends its queue before the supervisor ends |
| afakt quarantines the workload | What the harness hasn't sent, and the proxy's queue. The supervisor ends the proxy, and the server refuses the instance's token |
| The server records the instance's end first, such as when it takes a worker for lost | The proxy's queue, because the server refuses the token |
| The server is away | Nothing until the proxy's queue is full. Then the newest |
| The server restarts | What's in its queue, and the running totals of the metrics |
| The collector is away | What doesn't fit the server's queue |

The launch's record, the model requests, and the audit records don't depend on this telemetry.
