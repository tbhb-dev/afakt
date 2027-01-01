---
type: RFC Page
title: Example area page for agents
description: A complete example of architecture/agents/observability.md written in the proposed area standard, with matching YAML signal records.
x-afakt-id: 01mb7zaq6kebbacpqme3htpwqs
generated:
  by: antigravity/gemini
  at: "2027-01-01T06:35:00Z"
x-afakt-relations:
  part-of: [index.md]
tags: [observability, opentelemetry, agents]
sidebar: {label: "Example: agents", order: 6}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Example area page for agents

This page shows how `docs/src/content/docs/knowledge/engineering/architecture/agents/observability.md` looks once approved, following all seven required sections from [Area standard and schema](area-standard.md) and matching `internal/modules/agents/`.

---

## Questions

`agents` answers four of the six shared telemetry questions:

- **Q1 (Why did a run fail or never start?):** launch refusal reasons and terminal outcomes, plus links from failed launches to workload, workspace, and model failure traces.
- **Q2 (Where's a run now?):** immediate lifecycle log events (`queued`, `running`, `stopping`, `ended`), active launch gauges, and oldest queued launch age.
- **Q3 (Where did the time go?):** time from admission to harness running, and total time for collection and the whole launch.
- **Q6 (What happened to a request?):** HTTP request spans on the agents API linked to the submitted launch.

`agents` doesn't answer **Q4** (owned by `models`) or **Q5** (owned by `workloads` and `afakt-server` health), and never answers “what did the agent say or do” (owned by the session transcript and stored launch output).

## Traces

Every span below attaches `afakt.agent.id` and `afakt.agent_launch.id`, adding `afakt.workload.id` and `afakt.workload.instance.id` once bound. The shared `httpserver` wrapper provides the HTTP route span (`POST /api/v1/agent-tasks`, or `POST /api/v1/agent-launch-requests` on `main`).

| Span name | Emitting program | Parent or link | Propagation | Convention | Typical duration |
| --- | --- | --- | --- | --- | --- |
| `agents.launch.submit` | `afakt-server` | Child of inbound HTTP span. Records durable anchor `traceparent` on `agent_launches` | In-process `context.Context` | `afakt` (no OTel convention for agent task submission) | 1 to 50 ms |
| `agents.launch.create_workload` | `afakt-server` | Root of startup phase trace, Span Link to anchor `traceparent` | Temporal activity header from `temporal.workflow.start` | `afakt` (wraps `CreateAgentWorkload` activity) | 10 ms to 5 s |
| `agents.launch.collect` | `afakt-server` | Root of server collection span, Span Link to anchor `traceparent` and teardown trace | Durable anchor `traceparent` read from `agent_launches` | `afakt` (reads stored container output and workspace state) | 10 ms to 10 s |
| `agents.launch.conclude` | `afakt-server` | Child of `agents.launch.collect` | In-process `context.Context` | `afakt` (commits terminal outcome and revokes gateway binding) | 1 to 50 ms |

**No span for `FollowAgentLaunch`:** `FollowAgentLaunch` in `internal/modules/agents/internal/workflows/launch.go` has a 24-hour `StartToCloseTimeout`, so it opts out of the Temporal interceptor's activity span and doesn't leave a span open for hours. Progress and state transitions emit the log events below instead.

**No spans in `agentLaunch`:** workflow code replays after server restarts and logs only through `workflow.GetLogger(ctx)`.

## Log events

All log events emit through `telemetry.Scope.Event` -> `slog` -> `otelslog` with `trace_id` from the active span (or the launch anchor `trace_id` during long waits).

| Event name | Level | Emitting program | Question | Required attributes |
| --- | --- | --- | --- | --- |
| `agents.launch.queued` | `info` | `afakt-server` | Q2 | `afakt.agent.id`, `afakt.agent_launch.id`, `afakt.harness`, `afakt.launch.mode` |
| `agents.launch.refused` | `warn` | `afakt-server` | Q1 | `afakt.agent.id`, `afakt.agent_launch.id`, `afakt.launch.reason`, `error.type` |
| `agents.launch.running` | `info` | `afakt-server` | Q2 | `afakt.agent.id`, `afakt.agent_launch.id`, `afakt.workload.id`, `afakt.workload.instance.id`, `afakt.worker.id`, `afakt.llm.profile` |
| `agents.launch.stopping` | `info` | `afakt-server` | Q2 | `afakt.agent.id`, `afakt.agent_launch.id`, `afakt.workload.id`, `afakt.launch.reason` |
| `agents.launch.ended` | `info` (`error` when outcome is `lost`) | `afakt-server` | Q1, Q2 | `afakt.agent.id`, `afakt.agent_launch.id`, `afakt.launch.outcome`, `afakt.launch.reason`, `process.exit.code`, `vcs.repository.name` (when present) |

## Metrics

| Metric name | Instrument (unit) | Buckets | Question | Labels (closed counts) | Max label sets | Alarms or service level objectives (SLOs) |
| --- | --- | --- | --- | --- | --- | --- |
| `afakt.agent.launches` | Counter (`{launch}`) | None | Q1 | `afakt.harness` (3), `afakt.launch.mode` (2), `afakt.launch.outcome` (6), `afakt.launch.reason` (12, sparse) | ~150 | `worker-cannot-start-agents`, `agent-starts` objective |
| `afakt.agent.launches.active` | UpDownCounter (`{launch}`) | None | Q2 | `afakt.harness` (3), `afakt.launch.mode` (2), `afakt.workload.state` (4) | 24 | Dashboard |
| `afakt.agent.launch.queue_age` | ObservableGauge (`s`) | None | Q2, Q5 | `afakt.harness` (3) | 3 | `nothing-starts` |
| `afakt.agent.launch.start_duration` | Histogram (`s`) | `MediumBuckets` | Q3 | `afakt.harness` (3), `afakt.launch.mode` (2) | 6 | `agent-starts` objective (supplement to database) |
| `afakt.agent.launch.duration` | Histogram (`s`) | `LongBuckets` | Q3 | `afakt.harness` (3), `afakt.launch.outcome` (6) | 18 | Dashboard |

## Attributes

`agents` defines four closed-set attributes used across its signals (`afakt.harness`, `afakt.launch.mode`, `afakt.launch.outcome`, and `afakt.launch.reason`) and two correlation identifiers (`afakt.agent.id`, `afakt.agent_launch.id`, plus `afakt.agent_session.id` for Agent Client Protocol (ACP) sessions). Because `workloads` and `models` also attach `afakt.agent.id` and `afakt.agent_launch.id` when binding requests, these live in the shared registry in `architecture/observability/` rather than locally here.

`agents` doesn't introduce area-only attributes beyond the shared registry.

## Never recorded

- **Prompts, answers, and container output:** spans, logs, and metrics exclude prompt text (`stdinContent`), agent stdout, agent stderr, and workspace patches.
- **Harness command lists and raw settings:** afakt never logs `harnessSettings.allowedCommands` entries or arbitrary environment values verbatim. Record only validated bounded counts or presence.
- **Repository paths and branch filters on metrics:** `vcs.repository.name` appears only on spans and the `agents.launch.ended` log event, never on metric labels.
- **Launch IDs on metrics or resources:** `afakt.agent_launch.id` and `afakt.agent.id` never appear on metric labels or OpenTelemetry Protocol (OTLP) resource attributes.

## Not built yet

- On `main`, `internal/modules/agents/internal/app/launch_run.go` logs one warning (`"no workload for an agent launch"`) with `"launch_id"` and raw `err`. Migrating to `internal/modules/agents/telemetry` replaces `"launch_id"` with `afakt.agent_launch.id` and raw `err` with bounded `error.type` (`changes-001`).
- None of the spans (`agents.launch.submit`, `agents.launch.create_workload`, `agents.launch.collect`, `agents.launch.conclude`), metrics, or durable anchor `traceparent` storage in `agent_launches` exist on `main` yet.
- ACP turn and tool spans (`gen_ai.invoke_agent`, `gen_ai.execute_tool`) wait for ACP execution mode.

---

## Sample YAML signal records for `agents`

Once the operator approves `docs/cue/observability.cue`, `docs/src/telemetry/agents/` stores one YAML file per declared signal:

```yaml
# docs/src/telemetry/agents/span-launch-collect.yaml
type: Telemetry Span
x-afakt-id: 01mb7zbcj0fdb9w6r1m3xy78en
name: agents.launch.collect
area: agents
status: planned
question: Q3
emitter: afakt-server
kind: internal
propagation: Durable anchor traceparent read from agent_launches
link_to_anchor: true
semconv:
  source: afakt
  reason: No OpenTelemetry convention models collecting stored agent workload outputs.
attributes:
  - afakt.agent.id
  - afakt.agent_launch.id
  - afakt.workload.id
  - afakt.workload.instance.id
```

```yaml
# docs/src/telemetry/agents/metric-launch-start-duration.yaml
type: Telemetry Metric
x-afakt-id: 01mb7zbetcex3s0e5qcpezbe2p
name: afakt.agent.launch.start_duration
area: agents
status: planned
question: Q3
emitter: afakt-server
instrument: histogram
unit: s
buckets: medium
labels:
  - name: afakt.harness
    max_values: 3
    values: [claude, codex, agy]
  - name: afakt.launch.mode
    max_values: 2
    values: [headless, acp]
max_series: 6
semconv:
  source: afakt
  reason: Measures afakt-specific time from launch admission to harness running.
read_by:
  - agent-starts SLO (supplement to agent_launches database records)
```
