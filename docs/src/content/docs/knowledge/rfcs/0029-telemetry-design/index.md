---
type: RFC
title: Telemetry design for afakt
description: Proposes the spans, log events, metrics, semantic conventions, area standard, and module wiring for afakt's telemetry.
x-afakt-id: 01mb7zaq6dfd58d1zaafevgeeh
x-afakt-label: RFC-0029
x-afakt-rfc-status: draft
generated:
  by: antigravity/gemini
  at: "2027-01-01T06:35:00Z"
tags: [observability, opentelemetry, go]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Telemetry design for afakt

## Summary

afakt has [observability rules](../../../../../rules/engineering/observability.yaml), [Go observability rules](../../../../../rules/engineering/go/observability.yaml), and one table of span attributes for [calls that leave a process](../../engineering/architecture/observability/instrumentation.md#calls-that-leave-the-process), yet the repository still lacks a catalog of spans, log events, metrics, and attributes for the server, workers, workloads, and agent runs. [RFC-0018](../0018-module-layout/index.md) also leaves module telemetry wiring unspecified.

OpenTelemetry sits on the critical path before non-build agent runs move to production. Logs and metrics for server and worker, a span for each request, and a trace of each run come first. Token counts follow once the model route is in place, and harness telemetry comes later.

This RFC specifies:

1. **The questions telemetry answers**, and what belongs in another durable record instead.
2. **Cardinality and signal design rules**, settling metric label bounds, attributes on resources versus records, linked traces for hours-long runs, sampling, log events in place of span events, histogram buckets, per-repository usage, and compile-time checks against unlisted names.
3. **OpenTelemetry semantic conventions**, verified against the pinned Go OpenTelemetry release (`go.opentelemetry.io/otel v1.48.0`, which bundles `semconv/v1.45.0`) and `open-telemetry/semantic-conventions-genai`, plus the `afakt.*` attributes that fill what those conventions lack.
4. **The span tree of one agent run**, drawn against the destination design of [RFC-0018](../0018-module-layout/index.md), [RFC-0019](../0019-workload-trust-boundary/index.md), [RFC-0023](../0023-spiffe-identities/index.md), and the workload, storage, workspace, and model designs.
5. **Log events, metrics, and attributes**, with upper series budgets and the alarms and service level objectives (SLOs) that read them.
6. **A standard `observability.md` for each area** under `architecture/<area>/`, backed by a CUE schema and structured YAML signal records, with `agents` written out as a complete example.
7. **Wiring in the module layout**, defining how `internal/platform/telemetry`, per-module `telemetry/` declaration packages, `cmd/` wiring, `depguard`, layer tests, and `telemetrytest` fit RFC-0018.

Which collector afakt links in, where embedded mode stores telemetry, and how long records remain are outside this RFC. [Signals and attributes](signals.md#requirements-on-collectors-and-stores) states what this design needs from them.

## Pages

| Page | Covers |
| --- | --- |
| [Design rules](design-rules.md) | Questions telemetry answers, cardinality bounds, resource attributes, linked traces, sampling, log events over span events, histogram buckets, per-repository usage, unlisted-name checks, unrecorded values, and untrusted workload telemetry |
| [Semantic conventions](semantic-conventions.md) | Conformance to `semconv/v1.45.0` and `open-telemetry/semantic-conventions-genai`, custom `afakt.*` attributes with reasons, token counting at the model gateway, and deferred harness telemetry |
| [Span tree of a run](span-tree.md) | D2 span tree of one agent run, how linked phase traces solve hours-long launches, worker restart re-adoption, guest session loss, and spans that nothing can emit |
| [Signals and attributes](signals.md) | Resource and common attributes, log events, metrics catalog with upper series budgets and alarm or objective readers, and requirements on collectors and stores |
| [Area standard and schema](area-standard.md) | Standard sections for `architecture/<area>/observability.md`, CUE schema for pages and YAML signal records, and the rollout order of the first areas |
| [Example: agents](agents-example.md) | The `agents` area `observability.md` written out in full as an example, with matching YAML signal records |
| [Wiring in modules](module-wiring.md) | How `internal/platform/telemetry`, per-module `telemetry/` declaration packages, `cmd/` wiring, boundary wrappers, `osdrivers`, and `telemetrytest` work under RFC-0018 |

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
| Every harness's OpenTelemetry configuration points at afakt's collector | Defer harness OpenTelemetry configuration and ask for an explicit decision against the rule that afakt never sets harness telemetry variables | Setting environment variables for a vendor harness's telemetry conflicts with leaving harness provider traffic untouched. See decision 6 below |

## Decisions to make

Each decision below includes a recommendation marked proposed across the RFC pages.

| # | Question | Recommendation (proposed) | Page |
| --- | --- | --- | --- |
| 1 | Replace one hours-long run trace with linked phase traces (admission, startup, per-request model and egress traces, teardown) tied to a durable `traceparent` on the launch row? | Yes. Keeps every span under minutes and exports startup before work finishes, while surviving restarts and avoiding Temporal replay duplicates | [Span tree](span-tree.md#solving-long-running-work) |
| 2 | Don't emit OpenTelemetry Span Events (`Span.AddEvent`, `Span.RecordException`), and use trace-correlated structured log events with fixed event names instead? | Yes. Aligns with OpenTelemetry's deprecation of the Span Event API and streams events at once during long runs | [Design rules](design-rules.md#span-events-or-log-events) |
| 3 | Use explicit-bucket histograms with three standard bucket profiles (`Short`, `Medium`, `Long`) now, or turn on exponential histograms from the start? | Explicit buckets now so every store works without native-histogram configuration. Revisit switching through an SDK View once storage enables native histograms | [Design rules](design-rules.md#histogram-buckets-or-exponential-histograms) |
| 4 | Allow `afakt.llm.profile` (the operator's named accounts) as a metric label on token and model metrics, capped at 32 profiles, or keep accounts on spans and database rows only? | Allow `afakt.llm.profile` on `gen_ai.client.token.usage` and `afakt.model.requests` with a hard cap in configuration. Single-operator deployments have a small fixed set of accounts and directly ask how much token volume each account used | [Design rules](design-rules.md#what-may-be-a-metric-label) |
| 5 | Keep `vcs.repository.name` off all metric labels and answer per-repository usage from database rows and trace or log queries? | Yes. Repositories are an open set. Putting them in metric labels violates `observability-008` and grows series without bound | [Design rules](design-rules.md#usage-by-repository) |
| 6 | When harness telemetry arrives later, may afakt set a harness's own OpenTelemetry exporter variables (such as `OTEL_EXPORTER_OTLP_ENDPOINT`) to point at the worker receiver, or should afakt rely only on its own Agent Client Protocol (ACP) client instrumentation? | Wait for an explicit ruling before setting any harness telemetry variable. Instrument afakt's own ACP client first because it leaves the harness unaltered | [Semantic conventions](semantic-conventions.md#tokens-and-harness-telemetry) |
| 7 | Put all `go.opentelemetry.io/otel` imports inside `internal/platform/telemetry` alone (moving `internal/platform/retry`'s direct OTel calls behind `telemetry.CallRecorder`) and add `telemetry/` as a fifth RFC-0018 declaration folder? | Yes. Enforces `observability-014` with one `depguard` rule while letting `cmd/` check name uniqueness at startup, matching `actions/`, `alarms/`, `faults/`, and `settings/` | [Wiring in modules](module-wiring.md#who-may-import-opentelemetry) |
| 8 | Keep `afakt-guest`, `afakt-guest-init`, and `afakt-entrypoint` free of the OpenTelemetry SDK and let `afakt-workload-proxy` emit guest RPC spans? | Yes. Preserves RFC-0018 M28 minimal guest binaries while keeping full RPC trace propagation through `_meta.traceparent` | [Wiring in modules](module-wiring.md#guest-binaries) |
| 9 | Update `observability-014` wording to name `internal/platform/telemetry` and `telemetry/` declarations, and update `go-observability-004` to accept `*telemetry.Scope` in module `Deps` instead of raw OTel providers? | Yes, in the same change that merges the new `internal/platform/telemetry` package | [Wiring in modules](module-wiring.md#rule-updates) |
| 10 | Include `workspaces` among the first six areas that get an `observability.md` page (`agents`, `workloads`, `workspaces`, `models`, `identity`, `secrets`)? | Yes. Workspace hydration, diff, archive, park, and image builds own distinct slow operations and failure modes | [Area standard](area-standard.md#first-areas) |

## What changes on approval

Nothing in `architecture/`, `docs/cue/`, `docs/src/rules/`, or Go code changes in this RFC. Once approved, follow-up changes in order:

1. Add `docs/cue/observability.cue` and the `//docs:telemetry_test` check comparing YAML signal records with Go `telemetry/` declarations.
2. Add `observability.md` pages and YAML signal records for `agents`, `workloads`, `workspaces`, `models`, `identity`, and `secrets`.
3. Update `internal/platform/telemetry`, add boundary wrappers (`httpserver`, `temporalworker`, `retry`, `cli`), migrate `internal/platform/problemdetails` to read the active W3C trace ID and return `Afakt-Trace-Id`, and add `telemetry/` declaration packages to the first modules.
4. Update [observability architecture](../../engineering/architecture/observability/index.md), [instrumentation](../../engineering/architecture/observability/instrumentation.md), [observability rules](../../../../../rules/engineering/observability.yaml), [Go observability rules](../../../../../rules/engineering/go/observability.yaml), and RFC-0018 layer tests (`test/layers/modules_test.go`) to match.
