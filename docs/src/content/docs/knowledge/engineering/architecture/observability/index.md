---
type: Index
title: Observability architecture
description: How afakt records what it does, where the records go in each mode, and who reads them, for people and agents who build it.
status: draft
updated: "2027-01-01"
tags: [afakt, observability, architecture]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Observability architecture

Logs, traces, and metrics show what afakt did, and why. They're a part of the product: agents read them to find out why something failed, and the web UI shows them as evidence. They all use OpenTelemetry. Most of this isn't built yet. [Today](#today) says what exists.

## The whole in five minutes

![Harnesses in workloads, supervisors, workers, commands, and the web UI send telemetry to the collector in afakt server, and the server's own code does too. In embedded mode the collector writes to a store that afakt brings along. In hosted mode it sends everything to the operator's own stack. Agents, the web UI, and fault detectors read it back through one interface in the server. Fault reports and audit records take their own way to the database, without the collector.](./overview.d2)

- **Everything goes through one collector in the server.** A part of afakt doesn't know where its telemetry ends up.
- **One trace ID follows a request** from the command, through the server and its workflows, to the worker and the workload. Logs and errors have it too.
- **[Shared wrappers](instrumentation.md) do most of the work.** Ordinary code only logs. It seldom starts a span by itself.
- **Losing telemetry never stops the work.** It's a fault, though, and afakt reports it.
- **[Examples](examples.md) show a bad and a good way** for each kind of code.

The rules are in the [observability standard](../../../../../../rules/engineering/observability.yaml), and in the ones for [Go](../../../../../../rules/engineering/go/observability.yaml) and [Python](../../../../../../rules/engineering/python/observability.yaml).

## Kinds of records

They answer different questions, so they take different ways. They don't depend on each other. The trace ID connects them.

| Record | Answers | Where it goes | Is loss allowed? |
| --- | --- | --- | --- |
| Telemetry | What happened, and how long did it take? | The collector | Yes, a little |
| Fault report | What's wrong now, and who has to act? | The server's fault manager | No, each process repeats it |
| [Audit record](../audit/index.md) | Who did what, and was it allowed? | The database. A supervisor of a workload writes it to its own disk first | No. If afakt can't write one, [the action fails or a gap says so](../audit/writing.md#one-rule-for-each-branch) |
| Session transcript | What did the agent say and do? | Message streams that all sessions share | No |

The [fault manager](../fdir/index.md) is the planned part of the server that collects faults, and starts the recovery or an alarm.

## Where telemetry and fault management meet

- **afakt never sends a [fault report](../fdir/reports.md) as telemetry.** Otherwise, losing the collector would hide every other fault.
- **A [detector](../fdir/detectors.md) looks at the thing itself if it can.** For a full disk, it asks the system, and not yesterday's metrics. It reads telemetry only for what shows up nowhere else, such as a pattern across different computers.
- **Without telemetry, such a detector says that it doesn't know.** It never says that all is well.
- **A fault report has the trace ID.** From it, an agent that gets an alarm goes to the logs and spans.
- **A number alone never starts a recovery.** If launches take twice as long, that starts an investigation, because the number doesn't say what's wrong.

| While telemetry is down | |
| --- | --- |
| Still works | Fault reports, alarms, recovery, detectors that look by themselves, audit records, `/readyz`, and the [watchdog](../fdir/watchdog.md) outside the server |
| Doesn't work | Detectors that read logs or metrics, looking up a trace, and the numbers in the web UI |

## The path from each source

| Source | Sends to | Who says which workload it's from |
| --- | --- | --- |
| `afakt server` | The collector in the same process | |
| Workers | The server, over the connection that they already have | The server |
| Workload supervisors | The same, over their own connection | The server |
| Harnesses in a workload | An address on the worker, which passes it on | The worker. It replaces whatever the workload claims |
| The web UI | The server | The server, from the session |
| `afakt` commands that use the server | The server, over the connection that they already have | The server, from the sign-in |

**afakt can't trust telemetry from a workload.** It may be false or contain a secret, and there may be too much of it. The worker accepts only the fields that afakt knows, and limits the size, the rate, and the number of metric series for each workload. Prompts and tool output stay out unless the agent's profile enables them. No detector may start a recovery from it.

**A model request doesn't get afakt's trace ID,** because that would tell the vendor something about afakt. The gateway records a span of its own.

## Storage

| | Embedded mode | Hosted mode |
| --- | --- | --- |
| Where | A store that afakt brings along | The operator's own stack, over the OpenTelemetry Protocol (OTLP) |
| Example | [Not chosen yet](#choices-that-are-open) | Grafana with Loki, Tempo, and Mimir |
| How long | 14 days for logs and spans, 90 days for metrics, and a limit on disk space (proposed) | The operator decides |

Agents, the web UI, and detectors use one interface in the server for both, with an adapter for each store. They never talk to a store directly, so afakt checks who may read what in one place.

**If the store or the stack is away,** the collector keeps the data on disk, up to a limit. After that, it drops debug logs from harnesses first (proposed), and it never drops the server's own records before those. It counts what it drops. A detector looks at that count.

## What's settled

- Telemetry is OpenTelemetry, and a part of the product in both modes.
- afakt contains no code under the Affero General Public License (AGPL), so it can't bring Grafana, Loki, Tempo, or Mimir along.
- In hosted mode, telemetry goes to the operator's own stack.
- The trace ID is the only ID of a request, and responses have it as `Afakt-Trace-Id`.
- Harnesses send their telemetry to afakt.
- The wrappers for code come first. The built-in store comes with its first reader.

Everything else on these pages is a proposal.

## Choices that are open

| Choice | Recommendation |
| --- | --- |
| Which store embedded mode uses | VictoriaLogs for logs and spans, and VictoriaMetrics for metrics, as two programs that the server starts. Nobody has tested them on all three systems yet. |
| Whether the collector is the official one, linked into the server | Yes. It adds about 18 MB, and its latest version conflicts with a library of the built-in Temporal. |

**Nobody has to decide any of these before the code gets its wrappers.** Those only need an address to send to. Adding them later to finished code would be much more work.

## Today

- The server doesn't take in telemetry from other programs.
- Logs go to standard error with Go's `slog`. Some calls use the global logger.
- `afakt-server-next` and `afakt-worker-next` record [each request that they receive](instrumentation.md#requests-of-the-server-and-worker) in a span and a completion line, with its duration.
- If `OTEL_EXPORTER_OTLP_ENDPOINT` names a collector, `afakt-server-next` and `afakt-worker-next` also send their logger's records there. [Records of the server and worker](instrumentation.md#records-of-the-server-and-worker) lists the contents.
- Both send straight to that collector, and not through the server as [the table of paths](#the-path-from-each-source) proposes.
- On main today, `afakt workload create --local` and `run` send a span and a duration for each call to an image registry to a collector, if `OTEL_EXPORTER_OTLP_ENDPOINT` names one. [Sending to a collector](instrumentation.md#sending-to-a-collector) lists the contents.
- With `OTEL_EXPORTER_OTLP_ENDPOINT` set, the server and worker send the spans and durations of their requests to that collector.
- `afakt-server-next` records [each agent launch](instrumentation.md#agent-launches) in one trace, with a log line at its start and its end.
