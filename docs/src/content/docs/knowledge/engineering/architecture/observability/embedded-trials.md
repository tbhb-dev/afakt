---
type: Architecture
title: Local telemetry on a Mac
description: When recent evidence appears in the Victoria stores and what can disappear after a crash.
x-afakt-id: 01mb88232kehvs264py3yck1hh
x-afakt-architecture-status: wip
generated:
  by: codex/gpt-6.3-astra
  at: "2027-01-01T09:09:00Z"
tags: [afakt, observability, architecture]
sidebar: {label: Embedded trials, order: 3}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Local telemetry on a Mac

These trials on an Apple silicon Mac with macOS 27.2 tested the stores without the afakt collector. A record can appear in a query and still disappear after a crash.

## Embedded metrics

Prefer VictoriaMetrics for the next trial with afakt's collector. It handled the queries a fault detector needs. Both setups used VictoriaMetrics, which means the trial compared span stores only.

In a synthetic failure, a query by host and time showed memory pressure rising from 60 to 100 near the two errors in the trace. Over ten seconds, `max_over_time` put that worker above the test threshold of 80. The control worker peaked at 30.

One worker had stopped reporting and another had never reported. For both, `absent_over_time` returned 1. A detector can report unknown in either case without treating silence as a normal reading.

Before choosing the store, check whether the collector can replay samples after a [crash](#a-successful-write-can-disappear) without losing or double-counting them. In this trial, samples went straight to VictoriaMetrics.

## Where to keep the spans

One synthetic request crossed a command, server, workflow, worker, and guest. Of the five logs for that trace, two reported errors. Both options reproduced the parent chain. VictoriaLogs needed an adapter to write each span as a JSON record. VictoriaTraces accepted the OpenTelemetry trace directly.

| Measure | VictoriaLogs with VictoriaMetrics | Spans in VictoriaTraces alongside the pair |
| --- | --- | --- |
| First complete trace after the write response | 2.09 seconds with a time range | 22.86 seconds through Jaeger, 29.42 seconds through LogsQL |
| Resident memory at startup | 40.5 MiB | 57.0 MiB |
| Resident memory after the queries | 75.7 MiB | 110.5 MiB |

These are samples from one small run, polling about twice a second. The totals add the memory of each process and include the same metrics service in both columns. All connections used private Unix sockets.

With 14 days of retention for logs and spans, queries found records from 13 days ago and missed those from 15 days ago. A similar check for 90 days of metrics used 89 and 91 days. The stores returned success even for old writes they dropped.

### A successful write can disappear

The stores returned the earlier records after a clean restart. In a separate test the processes received `SIGKILL` within 3 ms of starting each write that returned success. After restart, queries found zero of 25 new metric samples. Both arrangements lost the five new logs and five new spans. This trial wrote directly to the stores.

Two more trials used fresh stores. After a stop at 7 seconds, the new data disappeared even though a query had already returned all five spans. At 14 seconds, the stores recovered the new data. A lookup by ID through Jaeger still returned 404 another 23 seconds after restart, while LogsQL returned all five spans. One run per delay can't establish a safe time to wait.

Before relying on these results, decide how much telemetry loss the product can tolerate. If a sender retries after a crash, check for duplicate records before counting failures. Keep fault reports and audit records on their [separate paths](index.md#kinds-of-records).

### Larger traces in VictoriaLogs

A direct test sent 100,000 synthetic records to VictoriaLogs 1.57.0 over a private Unix socket. Each of 20 synthetic traces had 5,000 records with span and parent IDs across five services. The test bypassed the collector.

Settings included `GOMAXPROCS=2` and a 128 MiB cache allowance.

At 0.90 seconds from the first write the count included all records. A trace lookup at 0.92 seconds returned zero rows. At 1.16 seconds the same lookup returned all 5,000 rows with the expected parent links. Check for missing spans even after the count looks right.

| Query after the records appeared | p95 over 20 calls |
| --- | --- |
| Fetch one complete trace | 37.4 ms |
| Read the first 100 records for a launch in time order | 23.3 ms |
| Find all 2,000 errors by severity and text | 23.5 ms |
| Count errors by launch | 17.6 ms |

Times include starting curl and decoding JSON.

A replay raised the raw error count for one launch from 100 to 101. Counting distinct record IDs still gave 100.

One new record took 5 seconds to appear on the live stream despite a 200 ms refresh interval. Check the [tail offset](https://docs.victoriametrics.com/victorialogs/querying/) before promising immediate updates.

## What fits on a Mac?

The [existing proposal](index.md#choices-that-are-open) pairs [VictoriaLogs](https://github.com/VictoriaMetrics/VictoriaLogs/blob/0df6f2010a95c35d879a5d4a0854dd808a5f6010/LICENSE) for logs and spans with [VictoriaMetrics](https://github.com/VictoriaMetrics/VictoriaMetrics/blob/23dfa5664490cbd3ae2d62af917f91a74a06c75f/LICENSE) for metrics. Both projects publish Apache 2.0 licenses. The trial favors the pair for quick access to recent evidence. For a native trace API, [VictoriaTraces](https://github.com/VictoriaMetrics/VictoriaTraces/blob/f0295d1f796d2c7880ee2fdaf899d0ba754f4d8a/LICENSE) offers an Apache 2.0 option at the cost of a third process.

Versions were VictoriaLogs 1.57.0, VictoriaMetrics 1.159.0, and VictoriaTraces 0.13.0. All three releases list binaries for macOS arm64, Linux amd64, and Windows amd64. Only the Mac binaries ran here. They had ad hoc signatures. Distribution signing and a full afakt collector under load need separate trials.

## Disk pressure

A disk threshold isn't a hard cap. With a 64 KiB target and three days of synthetic data, VictoriaLogs and VictoriaTraces each removed the oldest day but kept about 395 kB of files. Reserve room for the stores before offering capacity to the worker.

Raising the free space threshold above the size of the disk simulated a shortage. All three health checks still returned HTTP 200. Writes failed with 503 for logs and metrics and 429 for traces. Check the read-only gauges and dropped record counters too. A gap in observations must never look like a period without faults.

If a sandboxed server starts the stores as children, they inherit its sandbox. Include their files, listeners, and restart behavior in the service decision. The choice of store, its resource budget, and its packaging remain open.
