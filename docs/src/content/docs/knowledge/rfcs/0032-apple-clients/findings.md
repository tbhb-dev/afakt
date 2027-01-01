---
type: RFC Page
title: Trials and distribution research
description: What a sandboxed Mac job can start, how soon an operator can see a new trace, and which stores the license policy permits.
x-afakt-id: 01mb85skdzet0ay31eb4drkdy0
generated:
  by: codex/gpt-6.3-astra
  at: "2027-01-01T08:28:00Z"
x-afakt-relations: {part-of: [index.md]}
tags: [design-system, web-ui, deployment]
sidebar: {label: Findings, order: 1}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Trials and distribution research

These trials used macOS 27.2 on Apple silicon. They test parts of the [charter](index.md) in isolation.

## A sandboxed job can start a virtual machine

A temporary per-user job under `launchd` started a helper with App Sandbox inheritance. In both runs the helper could read a test file in its parent's container but couldn't read one outside. Only the second parent had the virtualization entitlement.

| Helper | Result with either parent |
| --- | --- |
| Inherits the sandbox only | Virtualization.framework refused the configuration with error 2, missing entitlement |
| Also has `com.apple.security.virtualization` | Started and stopped a VM without a guest disk, using Apple's `VZEFIBootLoader` |

A command-line client and a separately sandboxed client each exchanged a byte with the job over loopback. The job's private file remained unreadable to the sandboxed client. Anyone with access to the port could try the same exchange because the sample didn't authenticate callers.

These jobs used ad hoc signatures. The trial skipped registration through `SMAppService`, a Linux boot, and adoption after a worker restart.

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

Before relying on these results, decide how much telemetry loss the product can tolerate. If a sender retries after a crash, check for duplicate records before counting failures. Keep fault reports and audit records on their [separate paths](../../engineering/architecture/observability/index.md#kinds-of-records).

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

## Where does a local factory keep telemetry?

A person installs afakt on one Mac with no other services. When a launch fails, they should be able to follow the request from the server to the worker, see the relevant logs and tell whether the machine was short of memory. That needs a local store for traces, logs, and metrics. It doesn't require three stores or a separate dashboard.

Follow the [observability design](../../engineering/architecture/observability/index.md#storage). The server collects telemetry and checks who may read it. The apps query the server. Audit records and fault reports go directly to the database. A Mac that only contributes a worker uses its server's telemetry path and doesn't need a local stack.

### Licenses for the Mac download

| Choice | Consequence for afakt |
| --- | --- |
| Send telemetry to an operator's existing Loki, Mimir, and Tempo installation | Hosted mode already allows this. The operator supplies the stack. It doesn't meet the goal of a self-contained installation. |
| Link those stores into the server | The [architecture constraints](../../engineering/architecture/02-constraints.md) rule out linking code under the GNU Affero General Public License (AGPL). |
| Put their executables in the Mac download | Even if each program has its own process and the installer never runs it, including its binary in the download counts as distribution. The [current decision](../../engineering/architecture/observability/index.md#whats-settled) also rules out bringing those stores along. |
| Include a local store with a license that permits the intended distribution | Keep the choice common to embedded servers on every platform. Check the exact artifacts, dependencies, licenses, and notices before release. |

The upstream licenses for [Loki](https://github.com/grafana/loki/blob/49cc52b0b7befa0cfe660dafc47edb05f843e831/LICENSE), [Mimir](https://github.com/grafana/mimir/blob/ada96b32ff5fcca7b293cdd53507d223561f9a01/LICENSE) and [Tempo](https://github.com/grafana/tempo/blob/e206f3b26eb053753ac553a5260b9084a7a9fa8b/LICENSE) are AGPL version 3. Section 5 exempts the other independent works in an `aggregate`, but process boundaries alone can't establish whether the programs qualify. Redistributing binaries would still require preserving notices and meeting the corresponding source obligations in sections 4 to 6. Section 13 also covers offering source to remote users of a modified version. Review the actual release before changing policy.

### Could one download contain independent programs?

Consider a direct download of `afakt.app` with three signed executables under `Contents/Helpers`. Each project describes a mode that runs in one process ([Loki](https://grafana.com/docs/loki/latest/setup/install/local/), [Mimir](https://grafana.com/docs/mimir/latest/get-started/about-grafana-mimir-architecture/), and [Tempo](https://grafana.com/docs/tempo/latest/reference-tempo-architecture/deployment-modes/)). This doesn't establish that a specific release runs on Apple silicon with local storage.

The strongest case for independence would use unmodified stores that people can run on their own. Give them ordinary configuration files and separate data directories. Exchange telemetry and queries through published network protocols. Could an operator point the same server at an external installation without rebuilding afakt? Could another client use the stores without afakt? A private plug-in, shared internal data structures, or a dependency on changes to the stores would call that independence into question. The package layout alone can't settle the legal question.

For a release under the AGPL, review the following before distributing a copy.

| Question | Evidence to keep with the release |
| --- | --- |
| What did the recipient get? | Exact versions and checksums, the license texts, copyright notices, and a record of changes. Check that the download terms preserve recipients' rights under section 10. |
| Where can people get the source? | Under section 6(d), put clear links next to the binary download to the matching Corresponding Source at no extra charge. Include required build and installation scripts. Keep that source available even if upstream removes a release. A link to the latest branch won't do. |
| Who can use a modified store remotely? | If afakt modifies a store, check who interacts with that version over the network and how to offer those users its source under section 13. A local listener alone doesn't settle this if afakt forwards queries from other devices. |

[Apple's signature](https://developer.apple.com/library/archive/technotes/tn2206/_index.html) covers nested code. Replacing a helper can invalidate the enclosing app's signature. An external endpoint would let the operator run another build without changing the signed app. Section 6 ties its extra requirement for installation information to a transaction that transfers possession and use of a user product. Downloading software onto an existing Mac doesn't transfer the Mac. Supplying a computer with afakt on it could trigger that requirement. Review the actual transaction before drawing conclusions about signing keys.

This analysis concerns direct distribution. The [Mac App Store rules](https://developer.apple.com/app-store/review/guidelines/#hardware-compatibility) add restrictions on background processes and updates. A separate installer still distributes the binaries. For the current design, leave those three stores with the operator.

### What fits on a Mac?

The [existing proposal](../../engineering/architecture/observability/index.md#choices-that-are-open) pairs [VictoriaLogs](https://github.com/VictoriaMetrics/VictoriaLogs/blob/0df6f2010a95c35d879a5d4a0854dd808a5f6010/LICENSE) for logs and spans with [VictoriaMetrics](https://github.com/VictoriaMetrics/VictoriaMetrics/blob/23dfa5664490cbd3ae2d62af917f91a74a06c75f/LICENSE) for metrics. Both projects publish Apache 2.0 licenses. The trial favors the pair for quick access to recent evidence. For a native trace API, [VictoriaTraces](https://github.com/VictoriaMetrics/VictoriaTraces/blob/f0295d1f796d2c7880ee2fdaf899d0ba754f4d8a/LICENSE) offers an Apache 2.0 option at the cost of a third process.

Versions were VictoriaLogs 1.57.0, VictoriaMetrics 1.159.0, and VictoriaTraces 0.13.0. All three releases list binaries for macOS arm64, Linux amd64, and Windows amd64. Only the Mac binaries ran here. They had ad hoc signatures. Distribution signing and a full afakt collector under load need separate trials.

### Disk pressure

A disk threshold isn't a hard cap. With a 64 KiB target and three days of synthetic data, VictoriaLogs and VictoriaTraces each removed the oldest day but kept about 395 kB of files. Reserve room for the stores before offering capacity to the worker.

Raising the free space threshold above the size of the disk simulated a shortage. All three health checks still returned HTTP 200. Writes failed with 503 for logs and metrics and 429 for traces. Check the read-only gauges and dropped record counters too. A gap in observations must never look like a period without faults.

If the server starts the stores as children, they inherit its sandbox. Include their files, listeners, and restart behavior in the service decision. The choice of store, its resource budget, and its packaging remain open.
