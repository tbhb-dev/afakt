---
type: RFC Page
title: Example area page for agents
description: A complete example of architecture/agents/observability.md written in the area standard, with matching YAML signal records.
x-afakt-id: 01mb7zaq6kebbacpqme3htpwqs
generated:
  by: antigravity/gemini
  at: "2027-01-01T08:00:00Z"
x-afakt-relations:
  part-of: [index.md]
tags: [observability, opentelemetry, agents]
sidebar: {label: "Example: agents", order: 6}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Example area page for agents

This page shows how `docs/src/content/docs/knowledge/engineering/architecture/agents/observability.md` looks once a follow-up change adds it, following all seven required sections from [Area standard and schema](area-standard.md) and matching `internal/modules/agents/`.

---

## Questions

`agents` answers five of the six shared telemetry questions:

- **Q1 (Why did a run fail or never start?):** launch refusal reasons and terminal outcomes, plus links from failed launches to workload, workspace, and model failure traces.
- **Q2 (Where's a run now?):** immediate lifecycle log events (`queued`, `running`, `stopping`, `ended`), active launch gauges, and oldest queued launch age.
- **Q3 (Where did the time go?):** time from admission to harness running, and total time for collection and the whole launch.
- **Q5 (Is a server or worker unhealthy or filling up?):** oldest queued launch age (`afakt.agent.launch.queue_age`) feeds `nothing-starts` to detect stalled dispatch.
- **Q6 (What happened to a request?):** HTTP request spans on the agents API linked to the submitted launch.

`agents` doesn't answer **Q4** (owned by `models`), and never answers “what did the agent say or do” (owned by the session transcript and stored launch output).

## Traces

Every span below attaches `afakt.agent.id` and `afakt.agent_launch.id`, adding `afakt.workload.id` and `afakt.workload.instance.id` once bound. The shared `httpserver` wrapper provides the HTTP route span (`POST /api/v1/agent-tasks`, or `POST /api/v1/agent-launch-requests` on `main`).

| Span name | Emitting program | Parent or link | Propagation | Convention | Typical duration |
| --- | --- | --- | --- | --- | --- |
| `agents.launch.submit` | `afakt-server` | Child of inbound HTTP span. Records durable anchor `traceparent` on `agent_launches` | In-process `context.Context` | `afakt` (no OTel convention for agent task submission) | 1 to 50 ms |
| `agents.launch.create_workload` | `afakt-server` | Root of Trace 2a (`trace.WithNewRoot()`), Span Link to anchor `traceparent` | Reads anchor `traceparent` from `agent_launches` (or Temporal header for linking only) | `afakt` (wraps `CreateAgentWorkload` activity) | 10 ms to 5 s |
| `agents.launch.collect` | `afakt-server` | Root of Trace 5 (`trace.WithNewRoot()`), Span Link to anchor `traceparent` and `teardown_traceparent` (when present) | Durable anchor `traceparent` read from `agent_launches` and `teardown_traceparent` read from `workload_instances` | `afakt` (reads stored container output and workspace state) | 10 ms to 10 s |
| `agents.launch.conclude` | `afakt-server` | Child of `agents.launch.collect` | In-process `context.Context` | `afakt` (commits terminal outcome and revokes gateway binding) | 1 to 50 ms |

**No span for `FollowAgentLaunch`:** `FollowAgentLaunch` in `internal/modules/agents/internal/workflows/launch.go` has a 24-hour `StartToCloseTimeout`, so it opts out of the Temporal interceptor's activity span and doesn't leave a span open for hours. Progress and state transitions emit the log events below instead.

**No spans in `agentLaunch`:** workflow code replays after server restarts and logs only through `workflow.GetLogger(ctx)`.

## Log events

All log events emit through `telemetry.Scope.Event` -> `slog` -> `otelslog` with `trace_id` from the active span (or the launch anchor `trace_id` during long waits).

| Event name | Level | Message | Emitting program | Question | Required attributes |
| --- | --- | --- | --- | --- | --- |
| `agents.launch.queued` | `info` | `agent launch queued` | `afakt-server` | Q2 | `afakt.agent.id`, `afakt.agent_launch.id`, `afakt.harness`, `afakt.launch.mode` |
| `agents.launch.refused` | `warn` | `agent launch refused` | `afakt-server` | Q1 | `afakt.agent.id`, `afakt.agent_launch.id`, `afakt.launch.reason`, `error.type` |
| `agents.launch.running` | `info` | `agent launch running` | `afakt-server` | Q2 | `afakt.agent.id`, `afakt.agent_launch.id`, `afakt.workload.id`, `afakt.workload.instance.id`, `afakt.worker.id`, `afakt.llm.profile` |
| `agents.launch.stopping` | `info` | `agent launch stopping` | `afakt-server` | Q2 | `afakt.agent.id`, `afakt.agent_launch.id`, `afakt.workload.id`, `afakt.launch.reason` |
| `agents.launch.ended` | `info` (`error` on `lost` or internal failure) | `agent launch ended` | `afakt-server` | Q1, Q2 | `afakt.agent.id`, `afakt.agent_launch.id`, `afakt.launch.outcome`, `afakt.launch.reason`, `process.exit.code`, `afakt.workload.may_still_run`, `vcs.repository.name` (when present) |

## Metrics

| Metric name | Instrument (unit) | Buckets | Question | Labels (closed counts) | Max series (Cartesian) | Alarms or service level objectives (SLOs) |
| --- | --- | --- | --- | --- | --- | --- |
| `afakt.agent.launches` | Counter (`{launch}`) | None | Q1 | `afakt.harness` (3), `afakt.launch.mode` (2), `afakt.launch.outcome` (5), `afakt.launch.reason` (15) | 450 (~90 reachable) | `worker-cannot-start-agents`, `agent-starts` objective |
| `afakt.agent.launches.active` | UpDownCounter (`{launch}`) | None | Q2 | `afakt.harness` (3), `afakt.launch.mode` (2), `afakt.workload.state` (4) | 24 | Dashboard |
| `afakt.agent.launch.queue_age` | ObservableGauge (`s`) | None | Q2, Q5 | `afakt.harness` (3) | 3 | `nothing-starts` |
| `afakt.agent.launch.start_duration` | Histogram (`s`) | `MediumBuckets` | Q3 | `afakt.harness` (3), `afakt.launch.mode` (2) | 6 | `agent-starts` objective (supplement to database) |
| `afakt.agent.launch.duration` | Histogram (`s`) | `LongBuckets` | Q3 | `afakt.harness` (3), `afakt.launch.outcome` (5) | 15 | Dashboard |

## Attributes

`agents` owns and declares four closed-set classification attributes in `internal/modules/agents/telemetry` (matching [Wiring in modules](module-wiring.md#module-declarations-telemetry)):

| Attribute | Closed values | Allowed on | Why no OTel convention fits |
| --- | --- | --- | --- |
| `afakt.harness` | `claude`, `codex`, `agy` | span, log, metric | Coding-agent harness binary managed by afakt |
| `afakt.launch.mode` | `headless`, `acp` | span, log, metric | afakt execution driver mode |
| `afakt.launch.outcome` | `succeeded`, `failed`, `cancelled`, `timed-out`, `lost` | span, log, metric | afakt launch terminal outcomes (`internal/modules/agents/launch.go`) |
| `afakt.launch.reason` | 15 kebab-case reasons (`activity-not-started`, `workload-not-started`, `workload-not-removed`, `output-too-large`, `output-missing`, `answer-missing`, `harness-failed`, `time-limit`, `exit-unknown`, `repository-refused`, `ref-not-found`, `branch-not-found`, `commit-not-found`, `workspace-full`, `none`) | span, log, metric | afakt launch failure reasons (`agents/internal/domain/launch_outcome.go` and `workloads/workspace.go`) |

Other modules (`workloads`, `models`, and `workspaces`) also attach cross-area correlation identifiers (`afakt.agent.id`, `afakt.agent_launch.id`, `afakt.agent_session.id`, `afakt.workload.id`, `afakt.workload.instance.id`, `afakt.worker.id`), so those live in the shared registry in `architecture/observability/`.

## Never recorded

Beyond the shared exclusions in [What's never recorded](design-rules.md#whats-never-recorded):

- **Prompts, answers, and container output:** spans, logs, and metrics exclude prompt text (`stdinContent`), agent stdout, agent stderr, and workspace patches.
- **Harness command lists and raw settings:** afakt never logs `harnessSettings.allowedCommands` entries or arbitrary environment values verbatim. Record only validated bounded counts or presence.
- **Repository names on metrics:** `vcs.repository.name` appears only on spans and the `agents.launch.ended` log event, never on metric labels.

## Not built yet

- On `main`, `internal/modules/agents/internal/app/launch_run.go` logs one warning (`"no workload for an agent launch"`) with `"launch_id"` and raw `err`. Migrating to `internal/modules/agents/telemetry` replaces `"launch_id"` with `afakt.agent_launch.id` and raw `err` with bounded `error.type` (`changes-001`).
- None of the spans (`agents.launch.submit`, `agents.launch.create_workload`, `agents.launch.collect`, `agents.launch.conclude`), metrics, durable anchor `traceparent` storage in `agent_launches`, or `teardown_traceparent` storage in `workload_instances` exist on `main` yet.
- [Harness telemetry](semantic-conventions.md#harness-telemetry) from Claude Code and Codex is on the critical path and isn't built yet. Turns and tool calls of a run come from it. How it gets to afakt has a proposal of its own.
- Agent Client Protocol (ACP) turn and tool spans (`invoke_agent {gen_ai.agent.name}`, `execute_tool {gen_ai.tool.name}`) wait for ACP execution mode. They add to what Claude Code and Codex send, A new trial and a proposal of their own are to give `agy` and `agy acp` telemetry on parity with those two.

---

## Sample YAML signal records for `agents`

Once `docs/cue/observability.cue` merges, `docs/src/telemetry/agents/` stores one YAML file per declared signal:

```yaml
# docs/src/telemetry/agents/span-launch-collect.yaml
type: Telemetry Span
x-afakt-id: 01mb7zbcj0fdb9w6r1m3xy78en
name: agents.launch.collect
area: agents
status: planned
questions: [Q3]
emitters: [afakt-server]
kind: internal
propagation: Reads anchor traceparent from agent_launches and teardown_traceparent from workload_instances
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
questions: [Q3]
emitters: [afakt-server]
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

```yaml
# docs/src/telemetry/agents/log-launch-ended.yaml
type: Telemetry Log Event
x-afakt-id: 01mb7zbk0xf6v9y5g3q7x2m8rp
name: agents.launch.ended
area: agents
status: planned
questions: [Q1, Q2]
emitters: [afakt-server]
levels: [info, error]
level_note: Emits error when afakt.launch.outcome is lost or on internal afakt failure; info otherwise.
message: agent launch ended
attributes:
  - afakt.agent.id
  - afakt.agent_launch.id
  - afakt.launch.outcome
  - afakt.launch.reason
  - process.exit.code
  - afakt.workload.may_still_run
  - vcs.repository.name
```

```yaml
# docs/src/telemetry/agents/attr-harness.yaml
type: Telemetry Attribute
x-afakt-id: 01mb7zbp24f1a8n6k4v9c3t7ws
name: afakt.harness
area: agents
value_type: string
allowed_on: [span, log, metric]
closed_values: [claude, codex, agy]
why_no_semconv: OpenTelemetry has no attribute for afakt's managed coding-agent harness binaries.
```
