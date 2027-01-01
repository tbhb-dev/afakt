---
type: RFC
title: Telemetry design for afakt
description: Proposes the spans, log events, metrics, semantic conventions, production settings, area standard, and module wiring for afakt's telemetry.
x-afakt-id: 01mb7zaq6dfd58d1zaafevgeeh
x-afakt-label: RFC-0029
x-afakt-rfc-status: draft
generated:
  by: antigravity/gemini
  at: "2027-01-01T08:00:00Z"
tags: [observability, opentelemetry, go]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Telemetry design for afakt

## Summary

afakt has [observability rules](../../../../../rules/engineering/observability.yaml), [Go observability rules](../../../../../rules/engineering/go/observability.yaml), and one table of span attributes for [calls that leave a process](../../engineering/architecture/observability/instrumentation.md#calls-that-leave-the-process), yet the repository still lacks a catalog of spans, log events, metrics, production settings, and attributes for the server, workers, workloads, and agent runs. [RFC-0018](../0018-module-layout/index.md) also leaves module telemetry wiring unspecified.

OpenTelemetry sits on the critical path before non-build agent runs move to production. Logs and metrics for server and worker, a span for each request, a trace of each run, and the production telemetry settings come first. Token counts follow once the model route is in place, and harness telemetry comes later.

This RFC specifies:

1. **The questions telemetry answers**, and what belongs in another durable record instead.
2. **Cardinality and signal design rules**, settling metric label bounds, attributes on resources versus records, linked traces for hours-long runs, sampling, log events in place of span events, histogram buckets, per-repository usage, and compile-time checks against unlisted names.
3. **OpenTelemetry semantic conventions**, verified against the pinned Go OpenTelemetry release (`go.opentelemetry.io/otel v1.48.0`, which bundles `semconv/v1.45.0`) and `open-telemetry/semantic-conventions-genai v0.1.0`, plus the `afakt.*` attributes that fill what those conventions lack.
4. **The span tree of one agent run**, drawn against the destination design of [RFC-0018](../0018-module-layout/index.md) (including HTTP `api/guest/v1`), [RFC-0019](../0019-workload-trust-boundary/index.md), [RFC-0023](../0023-spiffe-identities/index.md), and the workload, storage, workspace, and model designs.
5. **Log events, metrics, and attributes**, with exact series budgets and the alarms and service level objectives (SLOs) that read them.
6. **A standard `observability.md` for each area** under `architecture/<area>/`, backed by a CUE schema and structured YAML signal records, with `agents` written out as a complete example.
7. **Wiring and production settings in the module layout**, defining how `internal/platform/telemetry`, per-module `telemetry/` declaration packages, `cmd/` wiring, production configuration, `depguard`, sandboxed and guest binaries under RFC-0018 M28, layer tests, and `telemetrytest` work together.

Which collector afakt links in, where embedded mode stores telemetry, and how long records remain are outside this RFC. [Signals and attributes](signals.md#requirements-on-collectors-and-stores) states what this design needs from them.

## Pages

| Page | Covers |
| --- | --- |
| [Design rules](design-rules.md) | Questions telemetry answers, cardinality bounds, linked traces, sampling, log events over span events, histogram buckets, per-repository usage, unlisted-name checks, unrecorded values, and untrusted workload telemetry |
| [Semantic conventions](semantic-conventions.md) | Conformance to `semconv/v1.45.0` and `open-telemetry/semantic-conventions-genai v0.1.0`, custom `afakt.*` attributes with reasons, token counting at the model gateway, and deferred harness telemetry |
| [Span tree of a run](span-tree.md) | Per-trace D2 diagrams of one agent run, linked phase traces, worker restart re-adoption, loss of a guest HTTP session and replay, and spans that nothing can emit |
| [Signals and attributes](signals.md) | Resource and common attributes, log events with fixed messages, metrics catalog with Cartesian series bounds, alarm or objective readers, and requirements on collectors and stores |
| [Area standard and schema](area-standard.md) | Standard sections for `architecture/<area>/observability.md`, CUE schema for pages and YAML signal records under `docs/src/telemetry/`, and the rollout order of the first areas |
| [Example: agents](agents-example.md) | The `agents` area `observability.md` written out in full as an example, with matching YAML signal records |
| [Wiring in modules](module-wiring.md) | How `internal/platform/telemetry`, per-module `telemetry/` declarations, production settings, `cmd/` wiring, boundary wrappers, `osdrivers`, M28 binaries, and `telemetrytest` work under RFC-0018 |

## What's settled

These rules and decisions bind this proposal:

- The rules in [observability.yaml](../../../../../rules/engineering/observability.yaml) and [go/observability.yaml](../../../../../rules/engineering/go/observability.yaml) stand, except where an open decision below proposes a narrow update.
- Telemetry is product data in every mode. Hosted mode sends signals over the OpenTelemetry Protocol (OTLP) to an external stack and reads them back through query adapters. Embedded mode stores them locally.
- The per-request identifier is the W3C trace ID (`trace_id` in logs and database columns, `Afakt-Trace-Id` on responses). No `traceparent` leaves afakt to a model provider.
- Shared wrappers come first, and Go logs export to OpenTelemetry through `otelslog`.
- Fault reports, audit records, and session transcripts are never telemetry. They link to telemetry through `trace_id` and IDs.
- A change removes the old way everywhere in the same change. Renaming a span, metric, or attribute doesn't leave an alias behind ([changes-001](../../../../../rules/engineering/changes.yaml#changes-001)).
- The harness remains the vendor's unaltered binary, running as process identifier (PID) 1 in its container (or child of the launcher with a terminal), with `exec` routed through `containerd`.
- Telemetry code specific to one operating system or hypervisor sits in that system's driver under `osdrivers`.

## Departures from earlier draft designs

Earlier draft notes proposed three points that clash with the rules above or with bounded cardinality. This RFC departs from them:

| Earlier draft proposal | Departure in this RFC | Reason |
| --- | --- | --- |
| `afakt-workload` puts `afakt.workload.id`, `afakt.agent.id`, and `afakt.agent_launch.id` on every span, metric, and log line, and the gateway tracks in-flight requests per launch | Keep all IDs off metric labels. Put them on span and log attributes only. Track in-flight model requests by bounded provider and credential source instead | `observability-009` forbids IDs on metric labels because each launch creates a new series |
| Capacity gauges named `agent.capacity.window.*` | Rename to `afakt.model.capacity.utilization` (ratio `0..1`) and `afakt.model.capacity.reset_seconds` under the `afakt.` prefix | `observability-007` requires custom metrics and attributes to use the `afakt.` prefix, and `changes-001` forbids keeping old aliases |
| Every harness's OpenTelemetry configuration points at afakt's collector | Defer harness OpenTelemetry configuration and ask for an explicit decision against the rule that afakt never sets harness telemetry variables | Setting environment variables for a vendor harness's telemetry conflicts with leaving harness provider traffic untouched. See decision 7 below |

## Decisions to make

Each decision below includes a recommendation marked proposed across the RFC pages.

| # | Question | Recommendation (proposed) | Page |
| --- | --- | --- | --- |
| 1 | Replace one hours-long run trace with linked phase traces (admission, workload creation, placement and startup, per-request model and egress traces, teardown, and server collection) tied to a durable anchor `traceparent` on `agent_launches` and `workload_instances`? | Yes. Keeps every span under minutes and exports startup before work finishes, while surviving restarts and avoiding Temporal replay duplicates | [Span tree](span-tree.md#solving-long-running-work) |
| 2 | Don't emit OpenTelemetry Span Events (`Span.AddEvent`, `Span.RecordException`), and use trace-correlated structured log events with fixed event names and messages instead? | Yes. Aligns with OpenTelemetry's deprecation of the Span Event API and streams events at once during long runs | [Design rules](design-rules.md#span-events-or-log-events) |
| 3 | Use explicit-bucket histograms with three standard bucket profiles (`ShortBuckets`, `MediumBuckets`, `LongBuckets`) now, or turn on exponential histograms from the start? | Explicit buckets now so every store works without native-histogram configuration. Revisit switching through an SDK View once storage enables native histograms | [Design rules](design-rules.md#histogram-buckets-or-exponential-histograms) |
| 4 | Allow `afakt.llm.profile` (capped at 16) on `gen_ai.client.inference.usage.*` counters and `afakt.model.requests`, or keep accounts on spans and database rows only? | Allow `afakt.llm.profile` (capped at 16) and `gen_ai.response.model` (capped at 16) with overflow mapped to `other`. Single-operator deployments have a small set of accounts and directly ask how much token volume each account used | [Design rules](design-rules.md#what-may-be-a-metric-label) |
| 5 | Keep `vcs.repository.name` off all metric labels and answer per-repository usage from new durable `models` request rows, launch repository storage, spans, and logs? | Yes. Repositories are an open set. Putting them in metric labels violates `observability-008` and grows series without bound | [Design rules](design-rules.md#usage-by-repository) |
| 6 | May the LLM gateway parse `gen_ai.response.model` and token usage counters from a read-only tee of provider responses without altering forwarded bytes or scanning for credentials? | Yes, read-only parsing of structured usage metadata only (forwarding every byte unchanged and omitting prompt or reply content). If declined, token counts wait for usage reports from provider APIs or opt-in harness telemetry | [Semantic conventions](semantic-conventions.md#tokens-and-harness-telemetry) |
| 7 | When harness telemetry arrives later, may afakt set a harness's own OpenTelemetry exporter variables (such as `OTEL_EXPORTER_OTLP_ENDPOINT`) to point at the worker receiver, or should afakt rely only on its own Agent Client Protocol (ACP) client instrumentation? | Wait for an explicit ruling before setting any harness telemetry variable. Instrument afakt's own ACP client first because it leaves the harness unaltered | [Semantic conventions](semantic-conventions.md#tokens-and-harness-telemetry) |
| 8 | Put all `go.opentelemetry.io/otel` imports inside `internal/platform/telemetry` (and `telemetrytest`) alone, scoping `depguard` to the RFC-0018 tree until legacy `internal/support/` retires, and add `telemetry/` as a fifth RFC-0018 declaration folder? | Yes. Enforces `observability-014` via `depguard` while letting `cmd/` check name uniqueness at startup, matching `actions/`, `alarms/`, `faults/`, and `settings/` | [Wiring in modules](module-wiring.md#who-may-import-opentelemetry) |
| 9 | Keep all four RFC-0018 M28 binaries (`afakt-guest`, `afakt-guest-init`, `afakt-entrypoint`, and `afakt-workload-proxy`) free of the OpenTelemetry SDK, with `afakt-workload-proxy` sending compact structured telemetry records over the supervisor-proxy pipe to `afakt-workload` for OTLP export? | Yes. Preserves M28's `linked_test` allowlist and the proxy's RFC-0019 sandbox without adding a new proxy network route or OTel dependencies | [Wiring in modules](module-wiring.md#guest-and-sandboxed-binaries-m28) |
| 10 | Adopt the proposed `[telemetry]` production settings (documented path per process, start-record propagation to `afakt-workload`, bounded queues, and `OTEL_GO_X_OBSERVABILITY=true` for SDK self-metrics)? | Yes. Satisfies the critical-path production settings requirement while keeping collector outages non-blocking (`observability-005`) | [Wiring in modules](module-wiring.md#production-telemetry-settings) |
| 11 | Update `observability-014` wording to name `internal/platform/telemetry` and `telemetry/` declarations, and update `go-observability-004` to accept `*telemetry.Scope` in module `Deps` instead of raw OTel providers? | Yes, in the same change that merges the new `internal/platform/telemetry` package | [Wiring in modules](module-wiring.md#rule-updates) |
| 12 | Include `workspaces` among the first six areas that get an `observability.md` page (`agents`, `workloads`, `workspaces`, `models`, `identity`, `secrets`)? | Yes. Workspace hydration, diff, archive, park, and image builds own distinct slow operations and failure modes | [Area standard](area-standard.md#first-areas) |
| 13 | For a program without a configured collector path, default to loopback (`127.0.0.1:4318` for HTTP, `4317` for gRPC) per approved rule [`observability-003`](../../../../../rules/engineering/observability.yaml#observability-003), replacing draft security control [`Telemetry off by default (C13)`](../../engineering/security/controls/telemetry-off-by-default.md), or keep standalone programs off without `OTEL_EXPORTER_OTLP_ENDPOINT`? | Follow approved rule `observability-003` with non-blocking export (`observability-005`), and update draft control `C13` to drop its off-without-address requirement while keeping its field-allowlist and no-error-text checks | [Wiring in modules](module-wiring.md#reconciling-observability-003-with-local-runs) |
| 14 | Add a new `teardown_traceparent` column on `workload_instances` and include the teardown `traceparent` in `POST /v1/workload-instances/{id}/end` so `agents.launch.collect` links directly to both teardown (Trace 4) and the admission anchor (Trace 1)? | Yes. Gives one-hop navigation from server collection back to worker teardown without scanning traces by `afakt.workload.instance.id` | [Span tree](span-tree.md#solving-long-running-work) |
| 15 | Extend `api/guest/v1`'s `GET /v1/health` response (`api/guest/v1/schemas/Health.yaml`) to return per-mount `statfs` used and free bytes for the guest disks so `afakt.worker.disk.bytes` covers guest disks as well as host storage? | Yes, with `afakt-workload` validating disk roles and clamping values per `observability-017`, while host `disk-full` recovery relies only on host `osdrivers/diskspace` probes | [Signals and attributes](signals.md#reading-host-and-guest-disk-space) |

## What changes on approval

Nothing in `architecture/`, `docs/cue/`, `docs/src/rules/`, `security/controls/`, or Go code changes in this RFC. Once approved, follow-up changes in order:

1. Add `docs/cue/observability.cue`, update `docs/cue/relations.cue` and `rules/docs/schemas/frontmatter.schema.json`, and add the `//docs:telemetry_test` check comparing YAML signal records with Go `telemetry/` declarations.
2. Add `observability.md` pages and YAML signal records for `agents`, `workloads`, `workspaces`, `models`, `identity`, and `secrets`.
3. Update `internal/platform/telemetry` (including production `[telemetry]` settings), migrate `internal/platform/retry` and `retrytest`, add boundary wrappers (`httpserver`, `temporalworker`, `cli`, `database`), migrate `internal/platform/problemdetails` to read the active W3C trace ID and return `Afakt-Trace-Id`, add `telemetry/` declaration packages to the first modules, extend `internal/platform/osdrivers/diskspace` and `internal/platform/osdrivers/memory` for used and available host bytes, add `traceparent` and `teardown_traceparent` columns (Decision 14), and extend `api/guest/v1/schemas/Health.yaml` for guest disk stats (Decision 15).
4. Update [observability architecture](../../engineering/architecture/observability/index.md), [instrumentation](../../engineering/architecture/observability/instrumentation.md), [Telemetry off by default (C13)](../../engineering/security/controls/telemetry-off-by-default.md) (Decision 13), [observability rules](../../../../../rules/engineering/observability.yaml), [Go observability rules](../../../../../rules/engineering/go/observability.yaml), and RFC-0018 layer tests (`test/layers/modules_test.go`) to match.
