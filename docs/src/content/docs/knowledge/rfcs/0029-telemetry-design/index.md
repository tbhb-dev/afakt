---
type: RFC
title: Telemetry design for afakt
description: Proposes the spans, log events, metrics, semantic conventions, production settings, area standard, and module wiring for afakt's telemetry.
x-afakt-id: 01mb7zaq6dfd58d1zaafevgeeh
x-afakt-label: RFC-0029
x-afakt-rfc-status: approved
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

OpenTelemetry sits on the critical path before non-build agent runs move to production. Logs and metrics for server and worker, a span for each request, a trace of each run, and the production telemetry settings come first. Token counts follow once the model route is in place. The telemetry that Claude Code and Codex send to afakt is on the critical path too. agy's gets a new trial and a proposal of its own.

This RFC specifies:

1. **The questions telemetry answers**, and what belongs in another durable record instead.
2. **Cardinality and signal design rules**, settling metric label bounds, attributes on resources versus records, linked traces for hours-long runs, sampling, log events in place of span events, histogram buckets, per-repository usage, and compile-time checks against unlisted names.
3. **OpenTelemetry semantic conventions**, verified against the pinned Go OpenTelemetry release (`go.opentelemetry.io/otel v1.48.0`, which bundles `semconv/v1.45.0`) and `open-telemetry/semantic-conventions-genai v0.1.0`, plus the `afakt.*` attributes that fill what those conventions lack.
4. **The span tree of one agent run**, drawn against the destination design of [RFC-0018](../0018-module-layout/index.md) (including HTTP `api/guest/v1`), [RFC-0019](../0019-workload-trust-boundary/index.md), [RFC-0023](../0023-spiffe-identities/index.md), and the workload, storage, workspace, and model designs.
5. **Log events, metrics, and attributes**, with exact series budgets and the alarms and service level objectives (SLOs) that read them.
6. **A standard `observability.md` for each area** under `architecture/<area>/`, backed by a CUE schema and structured YAML signal records, with `agents` written out as a complete example.
7. **Wiring and production settings in the module layout**, defining how `internal/platform/telemetry`, per-module `telemetry/` declaration packages, `cmd/` wiring, production configuration, `depguard`, sandboxed and guest binaries under RFC-0018 M28, layer tests, and `telemetrytest` work together.

Which collector afakt links in, where embedded mode stores telemetry, and how long records remain are outside this RFC. [Signals and attributes](signals.md#requirements-on-collectors-and-stores) states what this design needs from them.

How the telemetry of Claude Code and Codex gets from a workload to afakt has a proposal of its own. That proposal designs the path out of the workload, the proof of the sender, the exporter settings, Codex's log exporter, and the lists of what the intake removes. [A field that nothing lists passes](design-rules.md#what-passes-from-a-harness) in a harness's log records and spans, and so does the text of its errors.

## Pages

| Page | Covers |
| --- | --- |
| [Design rules](design-rules.md) | Questions telemetry answers, cardinality bounds, linked traces, sampling, log events over span events, histogram buckets, per-repository usage, unlisted-name checks, unrecorded values, and untrusted workload telemetry |
| [Semantic conventions](semantic-conventions.md) | Conformance to `semconv/v1.45.0` and `open-telemetry/semantic-conventions-genai v0.1.0`, custom `afakt.*` attributes with reasons, token counting at the model gateway, and the rules for the telemetry that a harness sends |
| [Span tree of a run](span-tree.md) | Per-trace D2 diagrams of one agent run, linked phase traces, worker restart re-adoption, loss of a guest HTTP session and replay, and spans that nothing can emit |
| [Signals and attributes](signals.md) | Resource and common attributes, log events with fixed messages, metrics catalog with Cartesian series bounds, alarm or objective readers, and requirements on collectors and stores |
| [Area standard and schema](area-standard.md) | Standard sections for `architecture/<area>/observability.md`, CUE schema for pages and YAML signal records under `docs/src/telemetry/`, and the rollout order of the first areas |
| [Example: agents](agents-example.md) | The `agents` area `observability.md` written out in full as an example, with matching YAML signal records |
| [Wiring in modules](module-wiring.md) | How `internal/platform/telemetry`, per-module `telemetry/` declarations, production settings, `cmd/` wiring, boundary wrappers, `osdrivers`, M28 binaries, and `telemetrytest` work under RFC-0018 |

## What's settled

These rules and decisions bind this design:

- The rules in [observability.yaml](../../../../../rules/engineering/observability.yaml) and [go/observability.yaml](../../../../../rules/engineering/go/observability.yaml) stand, except where a decision below changes one. [`observability-017`](../../../../../rules/engineering/observability.yaml#observability-017) and [`observability-010`](../../../../../rules/engineering/observability.yaml#observability-010) also [change for a harness's telemetry](design-rules.md#what-passes-from-a-harness).
- Telemetry is product data in every mode. Hosted mode sends signals over the OpenTelemetry Protocol (OTLP) to an external stack and reads them back through query adapters. Embedded mode stores them locally.
- The per-request identifier is the W3C trace ID (`trace_id` in logs and database columns, `Afakt-Trace-Id` on responses). No `traceparent` leaves afakt to a model provider.
- Shared wrappers come first, and Go logs export to OpenTelemetry through `otelslog`.
- Fault reports, audit records, and session transcripts are never telemetry. They link to telemetry through `trace_id` and IDs.
- A change removes the old way everywhere in the same change. Renaming a span, metric, or attribute doesn't leave an alias behind ([changes-001](../../../../../rules/engineering/changes.yaml#changes-001)).
- The harness remains the vendor's unaltered binary, running as process identifier (PID) 1 in its container (or child of the launcher with a terminal), with `exec` routed through `containerd`.
- Telemetry code specific to one operating system or hypervisor sits in that system's driver under `osdrivers`.
- Every harness's OpenTelemetry configuration points at afakt. The operator ruled this on 2026-12-18 and held to it on 2027-01-01, and the [observability architecture](../../engineering/architecture/observability/index.md#whats-settled) lists it. Harness telemetry isn't opt-in. Only its content is, through `telemetry_content`.
- A harness's unknown fields and error texts pass, and secrets stay out (operator, 2027-01-01). [What passes from a harness](design-rules.md#what-passes-from-a-harness) says how far that holds. afakt's own telemetry doesn't change.
- The telemetry of Claude Code and Codex to afakt is on the critical path (operator, 2027-01-01). The ruling didn't name agy. The operator has since asked for a new trial and a proposal that give `agy` and `agy acp` telemetry on parity with the other two harnesses.
- The rule that afakt doesn't alter a harness covers what the harness sends to the model. Where a harness sends its own telemetry is outside it (operator, 2027-01-01).
- Token counts build on the usage tap of the LLM gateway, and the gateway's [spend ledger](../../terms/spend-ledger.md) is the source of spend until credentials that read usage exist (operator, 2026-12-19). [Token counts](semantic-conventions.md#token-counts-from-the-gateways-usage-tap) builds on that.
- A repository name never labels a metric, because [`observability-008`](../../../../../rules/engineering/observability.yaml#observability-008) and [`observability-009`](../../../../../rules/engineering/observability.yaml#observability-009) keep open sets and identifiers out of labels. Database records, spans, and logs answer [usage by repository](design-rules.md#usage-by-repository).
- Only the package with the wrappers imports the OpenTelemetry packages that start spans or create metrics ([`observability-014`](../../../../../rules/engineering/observability.yaml#observability-014)).
- A program without a documented collector path sends to the loopback address ([`observability-003`](../../../../../rules/engineering/observability.yaml#observability-003)), and `OTEL_EXPORTER_OTLP_ENDPOINT` wins ([`observability-004`](../../../../../rules/engineering/observability.yaml#observability-004)). The draft control [C13](../../engineering/security/controls/telemetry-off-by-default.md) and the code on `main` don't send anything without that variable. A follow-up change updates both.
- The workload proxy sends its telemetry to the server on `workload/v1` ([RFC-0018](../0018-module-layout/api.md#workers-and-workloads)). The proxy and the guest programs link no OpenTelemetry SDK, and [rule M28](../0018-module-layout/rules.md#programs) holds them to what their lists name.

## Departures from earlier draft designs

Earlier draft notes proposed two points that clash with the rules above or with bounded cardinality. The rules answer both, so neither needs a ruling:

| Earlier draft proposal | Departure in this RFC | Reason |
| --- | --- | --- |
| `afakt-workload` puts `afakt.workload.id`, `afakt.agent.id`, and `afakt.agent_launch.id` on every span, metric, and log line, and the gateway tracks in-flight requests per launch | Keep all IDs off metric labels. Put them on span and log attributes only. Track in-flight model requests by bounded provider and credential source instead | `observability-009` forbids IDs on metric labels because each launch creates a new series |
| Capacity gauges named `agent.capacity.window.*` | Rename to `afakt.model.capacity.utilization` (ratio `0..1`) and `afakt.model.capacity.reset_seconds` under the `afakt.` prefix | `observability-007` requires custom metrics and attributes to use the `afakt.` prefix, and `changes-001` forbids keeping old aliases |

## Decisions

The operator approved this RFC on 2027-01-01, with these ten choices as the pages recommend them.

| # | Question | Decision | Page |
| --- | --- | --- | --- |
| 1 | A span [lasts minutes at most](../../engineering/architecture/observability/instrumentation.md#spans), so one span of hours is out. Should the phases of a run be separate traces, linked to a durable anchor `traceparent` on `agent_launches` and `workload_instances`? The other way is one trace for each launch, which the supervisor's spans join ([agent identity](../../engineering/architecture/agents/identity.md#telemetry), proposed there). Linked traces also leave `agentLaunch` without a workflow span | Linked traces: admission, workload creation, placement and startup, each model request and egress call, teardown, and collection. Each stays short, startup exports before the work ends, and a restart or a Temporal replay doesn't add a duplicate | [Span tree](span-tree.md#solving-long-running-work) |
| 2 | Don't emit OpenTelemetry Span Events (`Span.AddEvent`, `Span.RecordException`), and use trace-correlated structured log events with fixed event names and messages instead? | Yes. Aligns with OpenTelemetry's deprecation of the Span Event API and streams events at once during long runs | [Design rules](design-rules.md#span-events-or-log-events) |
| 3 | Use explicit-bucket histograms with three standard bucket profiles (`ShortBuckets`, `MediumBuckets`, `LongBuckets`) now, or turn on exponential histograms from the start? | Explicit buckets now so every store works without native-histogram configuration. Revisit switching through an SDK View once storage enables native histograms | [Design rules](design-rules.md#histogram-buckets-or-exponential-histograms) |
| 4 | Allow `afakt.llm.profile` (capped at 16) on `gen_ai.client.inference.usage.*` counters and `afakt.model.requests`, and `gen_ai.response.model` (capped at 16) on the counters? Operators and providers choose these names, so this is an exception to `observability-008` | Yes, with overflow mapped to `other`. A single-operator deployment has a small set of accounts, and the operator asks for the token count of each one | [Design rules](design-rules.md#what-may-be-a-metric-label) |
| 5 | Add `telemetry/` as a fifth declaration folder of RFC-0018, beside `actions/`, `alarms/`, `faults/`, and `settings/`? | Yes. It lets `cmd/` check at startup that names are unique, and a test compare them with the documented records | [Wiring in modules](module-wiring.md#module-declarations-telemetry) |
| 6 | Adopt the `[telemetry]` keys and defaults for the server and workers, with bounded queues and the SDK's own metrics (`OTEL_GO_X_OBSERVABILITY=true`) in hosted mode? | Yes. The critical path needs production settings, and a collector outage still doesn't block work | [Wiring in modules](module-wiring.md#production-telemetry-settings) |
| 7 | Change [`go-observability-004`](../../../../../rules/engineering/go/observability.yaml#go-observability-004), to give a module's constructor `*telemetry.Scope` instead of `TracerProvider` and `MeterProvider`? | Yes, in the same change that adds the new `internal/platform/telemetry` package | [Wiring in modules](module-wiring.md#rule-updates) |
| 8 | Include `workspaces` among the first six areas that get an `observability.md` page (`agents`, `workloads`, `workspaces`, `models`, `identity`, `secrets`)? | Yes. Workspace hydration, diff, archive, park, and image builds own distinct slow operations and failure modes | [Area standard](area-standard.md#first-areas) |
| 9 | Add a `teardown_traceparent` column on `workload_instances` and send the teardown `traceparent` in `POST /v1/workload-instances/{id}/end`, so `agents.launch.collect` links to both teardown (Trace 4) and the admission anchor (Trace 1)? | Yes. Gives one-hop navigation from server collection back to worker teardown without scanning traces by `afakt.workload.instance.id` | [Span tree](span-tree.md#solving-long-running-work) |
| 10 | Extend the response of `GET /v1/health` in `api/guest/v1` to return used and free bytes for each guest disk, so `afakt.worker.disk.bytes` covers guest disks as well as host storage? | Yes, with `afakt-workload` checking disk roles and clamping values per `observability-017`. Recovery from a full disk uses only host probes | [Signals and attributes](signals.md#reading-host-and-guest-disk-space) |

## What changes on approval

Nothing in `architecture/`, `docs/cue/`, `docs/src/rules/`, `security/controls/`, or Go code changes in this RFC. Follow-up changes make these, in order:

1. Add `docs/cue/observability.cue`, update `docs/cue/relations.cue` and `rules/docs/schemas/frontmatter.schema.json`, and add the `//docs:telemetry_test` check comparing YAML signal records with Go `telemetry/` declarations.
2. Add `observability.md` pages and YAML signal records for `agents`, `workloads`, `workspaces`, `models`, `identity`, and `secrets`.
3. Update `internal/platform/telemetry` (including production `[telemetry]` settings), migrate `internal/platform/retry` and `retrytest`, add boundary wrappers (`httpserver`, `temporalworker`, `cli`, `database`), migrate `internal/platform/problemdetails` to read the active W3C trace ID and return `Afakt-Trace-Id`, add `telemetry/` declaration packages to the first modules, extend `internal/platform/osdrivers/diskspace` and `internal/platform/osdrivers/memory` for used and available host bytes, add `traceparent` and `teardown_traceparent` columns (Decision 9), and extend `api/guest/v1/schemas/Health.yaml` for guest disk stats (Decision 10).
4. Update [observability architecture](../../engineering/architecture/observability/index.md), [instrumentation](../../engineering/architecture/observability/instrumentation.md), [Telemetry off by default (C13)](../../engineering/security/controls/telemetry-off-by-default.md), [workload identity](../../engineering/architecture/workloads/identity.md#telemetry) (which puts the workload ID on metrics), [observability rules](../../../../../rules/engineering/observability.yaml), [Go observability rules](../../../../../rules/engineering/go/observability.yaml), and RFC-0018 layer tests (`test/layers/modules_test.go`) to match.

Setting the telemetry of Claude Code and Codex and building its intake is on the critical path too. The [proposal on harness telemetry](https://github.com/tbhb-dev/afakt/pull/3514) designs that work, so this list doesn't order it. It also states the new wording of [`observability-017`](../../../../../rules/engineering/observability.yaml#observability-017) and [`observability-010`](../../../../../rules/engineering/observability.yaml#observability-010), and its build puts that wording into the rules file.
