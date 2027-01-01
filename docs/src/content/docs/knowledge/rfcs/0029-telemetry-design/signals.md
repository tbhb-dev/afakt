---
type: RFC Page
title: Log events, metrics, and attributes
description: Resource and common attributes, structured log events with fixed messages, metrics catalog with Cartesian series bounds, alarm and service level objective readers, and requirements on collectors and stores.
x-afakt-id: 01mb7zaq6he31sx21p7kw58x6v
generated:
  by: antigravity/gemini
  at: "2027-01-01T08:00:00Z"
x-afakt-relations:
  part-of: [index.md]
tags: [observability, opentelemetry]
sidebar: {label: Signals and attributes, order: 4}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Log events, metrics, and attributes

This page is the registry of resource and common record attributes, structured log events across afakt's critical path, the metrics catalog with exact Cartesian series bounds, alarm and service level objectives (SLOs) readers, and requirements on collectors and stores. Only `afakt.call.duration` exists on `main` today, and this RFC specifies the remaining signals. Label rules and series ceilings live in [Design rules](design-rules.md#what-may-be-a-metric-label).

The [telemetry that a harness sends](semantic-conventions.md#harness-telemetry) isn't in these tables. A harness chooses its own names, such as `claude_code.token.usage`. [What passes from a harness](design-rules.md#what-passes-from-a-harness) says which get through. A harness's token counts never add to the `gen_ai.client.inference.usage.*` counters here.

## Attributes on every record

### Resource attributes (per process)

| Attribute | Set on | Rule |
| --- | --- | --- |
| `service.name` | All signals, every exporting binary | Fixed binary name (`afakt-server`, `afakt-worker`, `afakt-workload`, `afakt-watchdog`, `afakt`, `af`, `afakt-web`). For sandboxed `afakt-workload-proxy`, the server records what the proxy sends under that name |
| `service.version` | All signals, every exporting binary | Binary version or `dev` |
| `deployment.environment.name` | All signals (required on logs) | Operator environment name (`prod`, `dev`, etc.) |
| `os.type` | All signals, every exporting binary | `linux`, `darwin`, or `windows` |
| `host.arch` | All signals, every exporting binary | `amd64` or `arm64` |
| `service.instance.id` | Long-lived services only (`afakt-server`, `afakt-worker`, `afakt-watchdog`) | Omitted on ephemeral supervisors (`afakt-workload`) and command-line tool runs to keep resource cardinality bounded |

### Common span and log attributes (when in scope)

Every span and structured log event attaches these record attributes whenever the corresponding context exists. None goes on resource attributes or metric labels.

| Attribute | Present when |
| --- | --- |
| `trace_id`, `span_id` | Active span context (populated automatically by `otelslog` on log records) |
| `afakt.record.id` | Every exported OpenTelemetry Protocol (OTLP) log record (random UUID for at-least-once deduplication) |
| `afakt.project.id` | Any project-scoped request, launch, workload, or secret action |
| `afakt.agent.id`, `afakt.agent_launch.id` | Any span or log event inside a launch |
| `afakt.workload.id`, `afakt.workload.instance.id` | Any span or log event for a workload instance |
| `afakt.worker.id` | Any worker-side span or server scheduler/worker API operation |
| `error.type` | Every failed span (`codes.Error`) and every `error`-level log event |

## Log events

Log levels follow [`observability-012`](../../../../../rules/engineering/observability.yaml#observability-012): `error` means afakt gave up, `warn` means something went wrong while afakt keeps going, `info` means a state change that matters later, and `debug` is off by default. Each event below has a fixed `otel.event.name` (also OTLP `EventName`) and the exact fixed message string listed. The server records the events of `afakt-workload-proxy`, which the proxy sends on `workload/v1`.

| Event name | Level | Message | Emitter | Question | Required attributes |
| --- | --- | --- | --- | --- | --- |
| `http.request.completed` | `info` (`warn` on 5xx) | `http request completed` | `afakt-server` | Q6 | `http.request.method`, `http.route`, `http.response.status_code`, `afakt.spiffe.id` (when authenticated), `error.type` (on 5xx) |
| `agents.launch.queued` | `info` | `agent launch queued` | `afakt-server` | Q2 | `afakt.agent.id`, `afakt.agent_launch.id`, `afakt.harness`, `afakt.launch.mode` |
| `agents.launch.running` | `info` | `agent launch running` | `afakt-server` | Q2 | `afakt.agent.id`, `afakt.agent_launch.id`, `afakt.workload.id`, `afakt.workload.instance.id`, `afakt.worker.id`, `afakt.llm.profile` |
| `agents.launch.stopping` | `info` | `agent launch stopping` | `afakt-server` | Q2 | `afakt.agent.id`, `afakt.agent_launch.id`, `afakt.workload.id`, `afakt.launch.reason` |
| `agents.launch.ended` | `info` (`error` on `lost` or internal failure) | `agent launch ended` | `afakt-server` | Q1, Q2 | `afakt.agent.id`, `afakt.agent_launch.id`, `afakt.launch.outcome`, `afakt.launch.reason`, `process.exit.code`, `afakt.workload.may_still_run`, `vcs.repository.name` (when present) |
| `agents.launch.refused` | `warn` | `agent launch refused` | `afakt-server` | Q1 | `afakt.agent.id`, `afakt.agent_launch.id`, `afakt.launch.reason`, `error.type` |
| `workloads.instance.reserved` | `info` | `workload instance reserved` | `afakt-server` | Q2 | `afakt.workload.id`, `afakt.workload.instance.id`, `afakt.worker.id` |
| `workloads.worker.adopted` | `info` | `worker adopted running workload` | `afakt-worker` | Q2, Q5 | `afakt.workload.id`, `afakt.workload.instance.id`, `afakt.worker.owner_epoch` |
| `workloads.container.exited` | `info` | `workload container exited` | `afakt-workload-proxy` | Q1, Q2 | `afakt.workload.id`, `afakt.workload.instance.id`, `container.name`, `process.exit.code` |
| `workloads.guest.session_lost` | `warn` | `guest control session lost` | `afakt-workload-proxy` | Q1, Q5 | `afakt.workload.id`, `afakt.workload.instance.id`, `afakt.workload.boot_id`, `error.type` |
| `workloads.guest.session_reconnected` | `info` | `guest control session reconnected` | `afakt-workload-proxy` | Q2 | `afakt.workload.id`, `afakt.workload.instance.id`, `afakt.workload.boot_id`, `afakt.workload.guest_starts` |
| `workloads.egress.denied` | `warn` | `workload egress denied` | `afakt-workload-proxy` | Q1 | `afakt.workload.id`, `afakt.workload.instance.id`, `afakt.egress.deny_reason`, `server.address`, `server.port` |
| `workloads.quarantined` | `error` | `workload quarantined` | `afakt-workload`, `afakt-server` | Q1, Q5 | `afakt.workload.id`, `afakt.workload.instance.id`, `error.type` |
| `workloads.link.connected` | `info` | `control link connected` | `afakt-worker`, `afakt-workload` | Q5 | `tls.protocol.version`, `tls.curve`, `server.address` |
| `workspaces.hydrated` | `info` (`error` on failure) | `workspace hydration finished` | `afakt-workload-proxy` | Q1, Q3 | `afakt.workload.id`, `afakt.workspace.source`, `afakt.workspace.hydrate_outcome`, `vcs.repository.name`, `vcs.ref.head.revision` |
| `models.request.completed` | `info` (`warn` on rate limit or refusal, `error` on upstream failure) | `model gateway request completed` | `afakt-server` | Q4, Q6 | `afakt.agent_launch.id`, `afakt.workload.id`, `gen_ai.provider.name`, `gen_ai.response.model`, `afakt.llm.profile`, `afakt.model.outcome`, `gen_ai.usage.input_tokens`, `gen_ai.usage.output_tokens`, `gen_ai.response.time_to_first_chunk` |
| `models.account.rate_limited` | `warn` | `model account rate limited` | `afakt-server` | Q1, Q4 | `gen_ai.provider.name`, `afakt.llm.profile`, `error.type` |
| `identity.credential.issued` | `info` | `identity credential issued` | `afakt-server` | Q6 | `afakt.identity.kind`, `afakt.identity.audience`, `afakt.spiffe.id` |
| `identity.verification.failed` | `warn` | `identity verification failed` | `afakt-server` | Q1, Q5 | `afakt.identity.kind`, `afakt.identity.audience`, `error.type` |
| `secrets.operation.failed` | `error` | `secret operation failed` | `afakt-server` | Q1, Q5 | `afakt.secret.id`, `afakt.secret.type`, `afakt.secret.operation`, `error.type` |
| `telemetry.label_cap.reached` | `warn` | `telemetry label cardinality cap reached` | Any exporting service | Q5 | `afakt.telemetry.attribute`, `afakt.telemetry.cap` |
| `telemetry.export.dropped` | `warn` | `telemetry export batch dropped` | Any exporting service | Q5 | `afakt.telemetry.signal`, `error.type` |

## Metrics catalog

Every metric uses Unified Code for Units of Measure (UCUM) units and closed-set labels. **Max series** states the exact **Cartesian product** of label counts (and notes the reachable bound when labels are functionally dependent or conditional). Metrics that exceed the default 500 Cartesian ceiling require an explicit `series_exception` in their YAML record (each stays under the 10,000 schema ceiling).

| Metric name | Instrument (unit) | Question | Labels (max values) | Max series (Cartesian) | Alarms or SLOs |
| --- | --- | --- | --- | --- | --- |
| `http.server.request.duration` | Float64Histogram, `ShortBuckets` (`s`) | Q3, Q6 | `http.request.method` (5), `http.route` (40), `http.response.status_code` (10) | 2,000 (exception: standard OTel HTTP route × status, <=400 reachable) | Server API objective (planned) |
| `http.server.active_requests` | Int64UpDownCounter (`{request}`) | Q5, Q6 | `http.request.method` (5), `http.route` (40) | 200 (<=80 reachable) | None (dashboard) |
| `afakt.call.duration` | Float64Histogram, `LongBuckets` (`s`) | Q3, Q5 | `afakt.call.operation` (20), `afakt.call.outcome` (4), `error.type` (25, only on `failed`) | 2,000 (exception: `main` retry histogram, 560 reachable) | Outbound dependency health |
| `afakt.agent.launches` | Int64Counter (`{launch}`) | Q1 | `afakt.harness` (3), `afakt.launch.mode` (2), `afakt.launch.outcome` (5), `afakt.launch.reason` (15) | 450 (~90 reachable) | `worker-cannot-start-agents`, `agent-starts` objective |
| `afakt.agent.launches.active` | Int64UpDownCounter (`{launch}`) | Q2 | `afakt.harness` (3), `afakt.launch.mode` (2), `afakt.workload.state` (4 active: `waiting`, `provisioning`, `created`, `running`) | 24 | None (dashboard) |
| `afakt.agent.launch.queue_age` | Float64ObservableGauge (`s`) | Q2, Q5 | `afakt.harness` (3) | 3 | `nothing-starts` |
| `afakt.agent.launch.start_duration` | Float64Histogram, `MediumBuckets` (`s`) | Q3 | `afakt.harness` (3), `afakt.launch.mode` (2) | 6 | `agent-starts` objective (supplement) |
| `afakt.agent.launch.duration` | Float64Histogram, `LongBuckets` (`s`) | Q3 | `afakt.harness` (3), `afakt.launch.outcome` (5) | 15 | None (dashboard) |
| `afakt.model.requests` | Int64Counter (`{request}`) | Q1, Q4 | `gen_ai.provider.name` (3), `afakt.llm.profile` (16), `afakt.llm.credential_source` (2), `afakt.model.outcome` (7) | 672 (exception: each profile fixes 1 provider and 1 source, 112 reachable) | `account-needs-sign-in`, `sign-in-renewal-fails` |
| `afakt.model.requests.active` | Int64UpDownCounter (`{request}`) | Q2, Q5 | `gen_ai.provider.name` (3), `afakt.llm.credential_source` (2) | 6 | None (dashboard) |
| `gen_ai.client.inference.duration` | Float64Histogram, `MediumBuckets` (`s`) | Q3, Q4 | `gen_ai.provider.name` (3), `gen_ai.operation.name` (2), `afakt.model.outcome` (7) | 42 | None (dashboard) |
| `gen_ai.client.inference.time_to_first_chunk` | Float64Histogram, `MediumBuckets` (`s`) | Q3 | `gen_ai.provider.name` (3), `gen_ai.operation.name` (2) | 6 | None (dashboard) |
| `gen_ai.client.inference.usage.input_tokens` | Int64Counter (`{token}`) | Q4 | `gen_ai.provider.name` (3), `gen_ai.operation.name` (2), `gen_ai.token.modality` (4), `gen_ai.response.model` (16), `afakt.llm.profile` (16) | 6,144 (exception: each profile fixes 1 provider and 1 operation, <=1,024 reachable) | Spend and usage dashboards |
| `gen_ai.client.inference.usage.output_tokens` | Int64Counter (`{token}`) | Q4 | `gen_ai.provider.name` (3), `gen_ai.operation.name` (2), `gen_ai.token.modality` (4), `gen_ai.response.model` (16), `afakt.llm.profile` (16) | 6,144 (exception: each profile fixes 1 provider and 1 operation, <=1,024 reachable) | Spend and usage dashboards |
| `gen_ai.client.inference.usage.cache_read.input_tokens` | Int64Counter (`{token}`) | Q4 | `gen_ai.provider.name` (3), `gen_ai.operation.name` (2), `gen_ai.token.modality` (4), `gen_ai.response.model` (16), `afakt.llm.profile` (16) | 6,144 (exception: each profile fixes 1 provider and 1 operation, <=1,024 reachable, subset of `input_tokens`) | Cache efficiency dashboards |
| `gen_ai.client.inference.usage.cache_write.input_tokens` | Int64Counter (`{token}`) | Q4 | `gen_ai.provider.name` (3), `gen_ai.operation.name` (2), `gen_ai.token.modality` (4), `gen_ai.response.model` (16), `afakt.llm.profile` (16) | 6,144 (exception: each profile fixes 1 provider and 1 operation, <=1,024 reachable, subset of `input_tokens`) | Cache efficiency dashboards |
| `afakt.model.token_refreshes` | Int64Counter (`{refresh}`) | Q1, Q5 | `gen_ai.provider.name` (3), `afakt.call.outcome` (4) | 12 | `sign-in-renewal-fails` |
| `afakt.model.capacity.utilization` | Float64ObservableGauge (`1`) | Q4, Q5 | `gen_ai.provider.name` (3), `afakt.llm.profile` (16), `afakt.model.window` (2) | 96 (32 reachable) | Capacity dashboards |
| `afakt.model.capacity.reset_seconds` | Float64ObservableGauge (`s`) | Q4, Q5 | `gen_ai.provider.name` (3), `afakt.llm.profile` (16), `afakt.model.window` (2) | 96 (32 reachable) | Capacity dashboards |
| `afakt.workload.instances` | Int64Counter (`{instance}`) | Q1 | `afakt.hypervisor` (4), `afakt.workload.outcome` (4), `afakt.worker.pool_hit` (2) | 32 | `worker-cannot-start-agents` |
| `afakt.workload.boot.duration` | Float64Histogram, `MediumBuckets` (`s`) | Q3 | `afakt.hypervisor` (4), `afakt.worker.pool_hit` (2) | 8 | None (dashboard) |
| `afakt.worker.disk.bytes` | Int64ObservableGauge (`By`) | Q5 | `afakt.worker.name` (32), `afakt.disk.role` (7), `system.filesystem.state` (2: `used`, `free`) | 448 | `disk-full` |
| `afakt.worker.memory.bytes` | Int64ObservableGauge (`By`) | Q5 | `afakt.worker.name` (32), `system.memory.state` (2: `used`, `available`) | 64 | `memory-short` |
| `afakt.worker.slots.used` | Int64ObservableGauge (`{slot}`) | Q2, Q5 | `afakt.worker.name` (32) | 32 | `nothing-starts`, `worker-cannot-start-agents` |
| `afakt.worker.slots.limit` | Int64ObservableGauge (`{slot}`) | Q5 | `afakt.worker.name` (32) | 32 | `nothing-starts` |
| `afakt.workload.egress.connections` | Int64Counter (`{connection}`) | Q1, Q5 | `afakt.egress.decision` (2), `afakt.egress.deny_reason` (8) | 16 (8 reachable) | `workload-not-contained` |
| `afakt.workload.egress.bytes` | Int64Counter (`By`) | Q5 | `network.io.direction` (2: `transmit`, `receive`) | 2 | None (dashboard) |
| `afakt.workload.guest.session_losses` | Int64Counter (`{loss}`) | Q1, Q5 | `afakt.hypervisor` (4), `error.type` (10) | 40 | Guest stability trend |
| `afakt.workload.policy_lease.age` | Float64ObservableGauge (`s`) | Q5 | `afakt.worker.name` (32) | 32 | Policy freshness detector |
| `afakt.workspace.hydrate.duration` | Float64Histogram, `MediumBuckets` (`s`) | Q3 | `afakt.workspace.source` (4), `afakt.workspace.hydrate_outcome` (8) | 32 | None (dashboard) |
| `afakt.workspace.extract.duration` | Float64Histogram, `MediumBuckets` (`s`) | Q3 | `afakt.workspace.source` (4), `afakt.call.outcome` (4) | 16 | None (dashboard) |
| `afakt.identity.issuances` | Int64Counter (`{credential}`) | Q5, Q6 | `afakt.identity.kind` (3), `afakt.identity.audience` (5), `afakt.call.outcome` (4) | 60 | Identity failure detector |
| `afakt.identity.verifications` | Int64Counter (`{verification}`) | Q5, Q6 | `afakt.identity.kind` (3), `afakt.identity.audience` (5), `afakt.call.outcome` (2) | 30 | `outside-credentials-refused` |
| `afakt.secrets.operations` | Int64Counter (`{operation}`) | Q1, Q5 | `afakt.secret.type` (10), `afakt.secret.operation` (6), `afakt.call.outcome` (4) | 240 | `keychain-closed` |
| `afakt.telemetry.dropped` | Int64Counter (`{record}`) | Q5 | `afakt.telemetry.signal` (3), `error.type` (6) | 18 | `telemetry-lost` detector |
| `afakt.telemetry.workload.rejected` | Int64Counter (`{record}`) | Q5 | `afakt.telemetry.reject_reason` (6) | 6 | Hostile workload telemetry detector |

### Reading host and guest disk space

`afakt.worker.disk.bytes` (planned) covers host storage (`afakt.disk.role = "host"`) and the configurable guest disks (`system`, `scratch`, `workspace`, `home`, `input`, `output`). Host probes and guest health checks supply those numbers:

1. **Host storage (`host`, planned extension):** on `main`, `internal/platform/osdrivers/diskspace` exports `Free(folder)`, which returns free bytes only. A planned extension to `internal/platform/osdrivers/diskspace` also returns used bytes so `afakt-worker` can report both `used` and `free` states directly from the host filesystem.
2. **Guest disks (`system`, `scratch`, `workspace`, `home`, `input`, `output`, Decision 10 of [Overview](index.md#decisions)):** a host sees only sparse backing-file allocation (`st_blocks`), not ext4 free blocks inside a running guest. To measure guest disk usage, this RFC extends `api/guest/v1`'s `GET /v1/health` response (`api/guest/v1/schemas/Health.yaml`) to return per-mount `statfs` used and free bytes for the mounted guest disks, which `afakt-workload-proxy` forwards to `afakt-workload`. `afakt-workload` checks each disk role against the closed set and clamps values to `[0, configured_disk_size]` (`observability-017`). It reports per-role totals to `afakt-worker`, which sums across active workloads without putting a workload ID on any metric label. Recovery never trusts them. Host-level `disk-full` recovery relies only on host `osdrivers/diskspace` probes.

## Alarms, detectors, and SLOs

Under this planned design, telemetry supplements durable product records and direct checks rather than replacing them:

- **Direct checks come first ([fault detectors](../../engineering/architecture/fdir/detectors.md)).** For a full disk or locked keychain on one computer, the local detector inspects the filesystem or keychain directly. Under this design, metrics (`afakt.worker.disk.bytes`, `afakt.worker.memory.bytes`, `afakt.workload.policy_lease.age`) drive **fill-rate forecasts** and **cross-worker trends** (such as sign-ins failing across every worker).
- **SLOs read database records first ([objectives](../../engineering/architecture/service-levels/objectives.md#indicators)).** `agent-starts` reads `agent_launches` because the database never drops rows during a collector outage. Planned telemetry metrics (`afakt.agent.launch.start_duration`, `http.server.request.duration`) back real-time dashboards and HTTP latency objectives that have no database table.
- **Alarms reading metrics or triggering telemetry queries (planned):**
  - `disk-full` and `memory-short`: trend forecasting on `afakt.worker.disk.bytes` and `afakt.worker.memory.bytes` alongside direct host probes.
  - `nothing-starts`: queue wait age (`afakt.agent.launch.queue_age`) compared with free slots (`afakt.worker.slots.limit - afakt.worker.slots.used`).
  - `worker-cannot-start-agents`: startup failure rates on `afakt.agent.launches` and `afakt.workload.instances` by worker and hypervisor.
  - `sign-in-renewal-fails` and `account-needs-sign-in`: `afakt.model.token_refreshes` and `afakt.model.requests` outcomes.
  - `telemetry-lost` (fault detector): reads `afakt.telemetry.dropped` directly in-process (plus drop counts from the collector's queue) so a downed collector can't hide its own outage.
- **Dispatched agents and the web UI read traces and logs back (planned)** through the server's telemetry reader interface:
  1. Look up a trace by `trace_id` (from an alarm occurrence, fault report, audit entry, or `Afakt-Trace-Id` header) together with its correlated log events.
  2. List all phase traces and log events for one `afakt.agent_launch.id`, `afakt.workload.id`, or `afakt.agent_session.id` within a time window.

## Requirements on collectors and stores

This RFC doesn't choose the collector, the embedded store, or retention periods. Any choice must meet six contracts:

1. **OTLP ingestion.** The collector accepts traces, metrics, and logs over OTLP HTTP or gRPC.
2. **Span Links and log trace fields.** Stores preserve Span Links, `EventName`, and log `trace_id` and `span_id`, so readers can follow every phase trace from the admission anchor back to its child phases and logs.
3. **Structured metadata indexing.** Logs and traces filter by `trace_id`, `afakt.agent_launch.id`, `afakt.workload.id`, and `vcs.repository.name` without promoting those fields into stream labels.
4. **Explicit-bucket histograms.** Stores accept explicit-bucket histograms out of the box and allow an upgrade to exponential (native) histograms later.
5. **Back pressure and shedding order.** A disk-backed queue sheds untrusted harness debug logs before server errors or launch spans, and exposes dropped-record counts for `telemetry-lost`.
6. **Non-blocking delivery.** Collector outages never block callers (`observability-005`).
