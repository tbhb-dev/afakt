---
type: RFC Page
title: Limits and failure
description: The size, rate, and series limits of harness telemetry, what's dropped first, what's counted, which faults there are, and what's lost when a hop or a run fails.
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

The same limits and dropping order apply to Claude Code, Codex, and agy. The numbers are proposals. They start from the [sizes of a short run](harness-settings.md#signals), and nobody has measured a long one.

| Where | Limit |
| --- | --- |
| Proxy: one export | 4 MiB, without compression, which Claude Code and Codex didn't use in the trials. A limit of 64 KiB would drop Codex's metrics |
| Proxy: connections to the name | 4 at once, apart from the [64 of the workload](../../engineering/architecture/workloads/network-egress.md#limits), so that telemetry can't take them all |
| Proxy: time to read one request | 10 seconds |
| Proxy: rate of each instance | 1 MiB and 50 requests a second, with 16 MiB at once |
| Proxy: queue | 16 MiB in memory |
| Proxy: exports on the way to the server | 2 at once |
| Server: one export | 4 MiB, which the server checks itself, and 10 seconds for its body to arrive |
| Server: content of one export | 10,000 records, spans, or points, 128 attributes on each, 100,000 attributes in all, 4 levels of nesting, and keys of 128 bytes |
| Server: exports parsed at once | 2 of one instance, and 8 in all |
| Server: strings | 1 KiB |
| Server: queue to the collector | 64 MiB, and 8 MiB of one instance, without a file on disk |
| Server: metric series | [3,000, and 500 new ones of one instance](identity-and-content.md#labels-and-series) |
| Server: new names in its log | [500 of each harness, and 50 that one instance brought first](identity-and-content.md#new-names) |

## Counting before parsing

**A limit that's checked on parsed data is too late.** An empty record is about 2 bytes on the wire and about 200 bytes in Go's memory. One export of 4 MiB can have about 2 million of them, which is about 400 MiB in the server that everyone shares. These figures come from arithmetic, and no trial measured them.

1. **The server takes one of the places for parsing before it reads the body.** Without a free one, it answers 429 at once. The proxy keeps the export in its queue and sends it again (proposed). Because the server takes a place before the body arrives, for up to 10 seconds, four workloads that somebody has taken over can hold all 8 places with slow bodies. The others then get 429 and send again, an acceptable cost because it only delays telemetry unless it lasts until their queues fill.
2. **It reads at most 4 MiB, within 10 seconds.** The proxy's limit doesn't count here, because a guest may have taken the proxy over.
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

Since the proxy doesn't parse an export, it goes by signal alone. A trial showed the severities debug, info, and warn in Codex's logs, and none in Claude Code's. The agy trial recorded info in both modes and error in both HTTP 400 runs.

**The harness doesn't learn about a drop.** It gets success, or an error that the OpenTelemetry Protocol (OTLP) doesn't retry. Dropping never stops or slows the harness.

## What's counted

Names and values from a workload stay off these counters. Their labels are the reason, the harness, and the signal, each from a closed set, so a hostile workload can't add a series by choosing what it sends.

| Metric | Counts |
| --- | --- |
| `afakt.telemetry.workload.rejected` | What a limit or a rule refused or removed, with an `afakt.telemetry.reject_reason` from the table below |
| `afakt.telemetry.workload.redacted` | Matches of the [filter for secrets](identity-and-content.md#secrets) (proposed) |
| `afakt.telemetry.workload.unlisted` | Fields, events, and spans with [a name that the server doesn't know](identity-and-content.md#new-names). They pass (proposed) |
| `afakt.telemetry.dropped` | What the queues dropped, and what the collector didn't take |

[RFC 0029 lists six rejection reasons](https://github.com/tbhb-dev/afakt/blob/89fc53db3bec9f1a5c27a69a0f1ceecc85f829d4/docs/src/content/docs/knowledge/rfcs/0029-telemetry-design/semantic-conventions.md#L169), including `invalid`. This RFC proposes one more, `content_omitted`.

| `afakt.telemetry.reject_reason` | Counts |
| --- | --- |
| `size_limit` | An export over a limit on its bytes or its content |
| `rate_limit` | An export over the proxy's rate |
| `series_limit` | A metric point of a new series over the limit |
| `untrusted_claim` | A [claim of identity or owner](identity-and-content.md#claims-of-identity-or-owner) that the server removed |
| `content_omitted` | A [prompt, tool content](identity-and-content.md#prompts-and-tool-content), or [body](identity-and-content.md#request-and-response-bodies) that the server removed |
| `unknown_field` | A metric, a metric point's key, or a resource attribute that isn't on a list, an exponential histogram, and a field that the server's protobuf types don't know |
| `invalid` | An export that isn't valid OTLP, a metric point that isn't a delta, or one with other bucket bounds |

**`redacted` isn't a count of leaks,** because it counts matches. A match can be harmless text or the same secret again, and a secret that the filter misses isn't in the count.

**A normal run counts some too** (proposed), such as Codex's tool arguments, exponential histograms, and `host.name`.

The proxy doesn't have metrics of its own. It sends its counts with its next request to the server.

## Refused and lost exports

Once the proxy has taken an export, the harness doesn't keep it, so what becomes of a refused one is up to the proxy (proposed):

| What happens | What the proxy does |
| --- | --- |
| It has no token for telemetry, such as when the server is away for longer than a token lasts | It keeps its queue, and asks the supervisor for a token |
| The server answers 401 | It asks for a new token and sends the export again, which it still has. A second 401 waits like a 503 |
| The server answers 403 for an ended or quarantined instance | It drops its queue |
| The server refuses the export for its size or content | It drops that export. The server counted it |
| The server answers 429 or 503, or doesn't answer | It keeps the export and sends it again |
| A new export finds the queue full, or passes the rate limit | It drops the newest, and counts it |

**The wait between tries starts at 1 second and doubles up to 30 seconds,** with a random part, so that proxies don't come back together. If the server's `Retry-After` is longer, the proxy waits that long. It keeps trying each export. The size of its queue bounds how much waits.

Over the limit of series, the server drops only the points of new series. When a proxy or a server ends, its queue goes with it, and so do the proxy's unsent counts. Nobody can count records that never arrived.

## A slow or absent collector

**A slow collector doesn't slow the harness.** The proxy answers before it sends anything to the server, and the server before it sends anything to the collector. This matters, because Codex waited 35 seconds at its end on an address that never answered, and Claude Code about 2 seconds. A refused connection didn't cost either of them any time.

**The server sends each batch once,** with a limit of 10 seconds, and without a second try, as [its own exporters do](https://github.com/tbhb-dev/afakt/blob/a1480d642a94c289cb6cfeae3214be5281fd221b/internal/platform/telemetry/telemetry.go#L135-L151). The server drops a batch whose send fails, and loses the records that a collector rejects from a batch that it otherwise takes. At the first failure, the server writes one warning and reports [`telemetry-lost`](../../engineering/faults/telemetry-lost.md). It counts what it loses.

## Faults

A launch and its harness run on through each of these, and no recovery starts from any of them. The pieces that build each one add its page to the fault catalog, beside [`telemetry-lost`](../../engineering/faults/telemetry-lost.md).

| Fault | What happens (proposed) |
| --- | --- |
| No token for telemetry, at the start, or at a renewal | The supervisor requests it with the instance's other tokens. Without one, the launch goes on with a warning in the supervisor's log. Meanwhile, the proxy keeps its queue and asks again, and loses only what doesn't fit |
| Intake refuses or throttles | The server counts a refusal for size or content by its reason. After a 429 or 503, the proxy tries again and writes a debug line. If throttling lasts, its queue overflows, and it counts that |
| A queue overflows | The newest goes. The server counts its own drops, and the proxy sends its count with its next request |
| Something stops with records waiting | The proxy gets [5 seconds after the guest stops](path.md#the-proxy), and writes the number that it couldn't send to its log. A server that stops gives its queue 5 seconds, and logs the number that's left |
| A harness doesn't send what it has | Nothing on the way can see it. If a launch ends and nothing came from its instance, the server writes one warning with the launch's ID. afakt doesn't detect a missing part, as after a failed `codex exec` run |

## What's lost

| When | Lost |
| --- | --- |
| Claude Code ends by itself, or Codex ends with success | Nothing on the way to the server, if it takes the proxy's queue in [the 5 seconds after the guest stops](path.md#the-proxy). Each harness sends what's left as it ends. That doesn't show that the collector got it, because the server answers before it exports |
| A `codex exec` run that fails | What Codex hadn't sent. Codex [ends the process](https://github.com/openai/codex/blob/cc8ab2ea5654c15673ca3095fee461c88429a0c3/codex-rs/exec/src/lib.rs#L1867-L1869) without sending it. In [trials](trials.md#settings-and-failure), a run that failed at once didn't send anything, and one that failed after 6 seconds sent its first log events only |
| The trial kills agy during a run | The Linux [failure trial](trials.md#agy) recorded one dropped export in print mode. The shared proxy drain covers only exports that reached its queue |
| A harness ends before it sent, such as after a crash or at its time limit | What the harness hadn't sent. Claude Code sends logs every 5 seconds and metrics every 60 [by default](https://code.claude.com/docs/en/monitoring-usage#common-configuration-variables). If the supervisor destroys the machine, the proxy's queue too, because [it ends the proxy at once](../0019-workload-trust-boundary/processes.md#isolating-a-workload) |
| An [egress block](path.md#the-proxy) is on, and the control connection goes on | What the harness sends during the block. What the proxy had taken still goes to the server |
| The guest's session ends | What the harness hasn't sent. The proxy doesn't take anything new, and sends its queue before the supervisor ends |
| afakt quarantines the workload | What the harness hasn't sent, and the proxy's queue. The supervisor ends the proxy, and the server refuses the instance's token |
| The server records the instance's end first, such as when it takes a worker for lost | The proxy's queue, because the server refuses the token |
| The server is away | Nothing until the proxy's queue is full. Then the newest |
| The server stops or restarts | What it doesn't send in the 5 seconds that it gives its queue, and the running totals of the metrics. After a crash, the whole queue |
| The collector is away or fails | Each batch that the server sends then, which it drops after the failed send, and what doesn't fit its queue meanwhile |

The launch's record, the model requests, and the audit records don't depend on this telemetry.
