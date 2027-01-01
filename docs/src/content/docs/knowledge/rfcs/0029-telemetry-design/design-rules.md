---
type: RFC Page
title: Design rules for traces, logs, and metrics
description: The questions telemetry answers, cardinality budgets, resource versus record attributes, linked traces, sampling, log events, histogram buckets, unlisted-name checks, and untrusted workload telemetry.
x-afakt-id: 01mb7zaq6efe59s3w8evjjg068
generated:
  by: antigravity/gemini
  at: "2027-01-01T08:00:00Z"
x-afakt-relations:
  part-of: [index.md]
tags: [observability, opentelemetry]
sidebar: {label: Design rules, order: 1}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Design rules for traces, logs, and metrics

## Questions telemetry answers

Every span, log event, and metric in afakt must specify at least one of these six questions. Authors don't add signals that serve none of them.

| ID | Question | Primary signals |
| --- | --- | --- |
| Q1 | Why did a run fail or never start? | Traces, error and warn log events, outcome counters |
| Q2 | Where's a run now? | Lifecycle log events, active gauges, queue-age gauge |
| Q3 | Where did the time go? | Phase spans, duration histograms |
| Q4 | What token volume did a model and account use? | Model gateway spans, `gen_ai.client.inference.usage.*` counters, durable database request records |
| Q5 | Is a server or worker unhealthy or filling up? | Disk, memory, slot, queue, and drop gauges, plus detector log events |
| Q6 | What happened to a request? | HTTP request spans, completion log lines, `Afakt-Trace-Id` |

**Not a telemetry question: what did the agent say or do?** The session transcript (stored per session in JetStream, with prompt and answer records in the database) answers that. afakt's own telemetry never duplicates prompts, model replies, or tool output. A harness's telemetry has them under an agent profile with `telemetry_content: include`. Without it, a part of them can still arrive in [the harness's error text or a field that nothing lists](#what-passes-from-a-harness).

**Not telemetry: fault reports and audit records.** Both go to their own durable stores (`observability-016`). They record `trace_id` so an operator or an agent dispatched on an alarm can jump straight to the matching spans and logs.

## What may be a metric label

Rule [`observability-008`](../../../../../rules/engineering/observability.yaml#observability-008) requires every metric label value to come from a closed set stated in code, and [`observability-009`](../../../../../rules/engineering/observability.yaml#observability-009) keeps identifiers out of metric labels.

### Allowed versus forbidden labels

| Category | Allowed on metrics? | Examples |
| --- | --- | --- |
| Closed enums declared in Go | Yes | `afakt.harness`, `afakt.launch.outcome`, `afakt.hypervisor`, `afakt.disk.role`, `afakt.egress.deny_reason`, `error.type` (fault slugs and bounded error codes) |
| Matched HTTP route templates | Yes | `http.route` (matched pattern only, never raw URL path), `http.request.method`, `http.response.status_code` |
| Small operator-configured sets with a hard cap | Only with explicit cap | `afakt.llm.profile` (capped at 16 profiles), `afakt.worker.name` (capped at 32 workers), both mapping overflow to `other` |
| Bounded model provider and model identifiers | Only with allowlist or cap | `gen_ai.provider.name` (3 values), `gen_ai.response.model` (capped at 16 distinct models per server, overflow mapped to `other`) |
| Any per-resource or per-run identifier | **Never** | `afakt.agent.id`, `afakt.agent_launch.id`, `afakt.agent_session.id`, `afakt.workload.id`, `afakt.workload.instance.id`, `afakt.secret.id`, `trace_id` |
| Open-ended user or external names | **Never** | `vcs.repository.name`, branch names, container image digests, file paths, hostnames of arbitrary egress destinations, `afakt.call.subject` |

**Settling the earlier `afakt-workload` clash.** Earlier design notes had `afakt-workload` stamp `afakt.workload.id`, `afakt.agent.id`, and `afakt.agent_launch.id` onto every span, metric, and log line, and proposed an “in-flight requests per launch” gateway metric. That violates `observability-009`. In this design, those IDs appear on **spans and log records only**, never on metric labels. The gateway measures in-flight model requests per `(gen_ai.provider.name, afakt.llm.credential_source)`.

### Series budget per metric

Each metric in an area's `observability.md` and YAML record states its upper series bound, computed as the **full Cartesian product** of its label value counts (noting the tighter reachable bound too when functional dependencies or conditional labels apply):

- **Default ceiling:** at most **500** Cartesian label combinations per process.
- **Justified exceptions:** up to **10,000** Cartesian combinations only when the metric record gives an explicit `series_exception` reason and reachable series remain bounded (for example, standard OpenTelemetry HTTP server metrics across all routes, existing `main` retry histograms where `error.type` appears only on failed calls, or GenAI `v0.1.0` token counters whose five labels include required `gen_ai.operation.name` and `gen_ai.token.modality` for 6,144 Cartesian combinations with at most 1,024 reachable).
- **Histograms:** keep active label combinations low (typically under **100**), because each explicit-bucket histogram expands to `buckets + 2` time series per label set in Prometheus-compatible stores.
- **Overflow bucket (`other`) for capped sets (planned):** for operator-managed sets (`afakt.llm.profile`, `gen_ai.response.model`, `afakt.worker.name`), the planned shared wrapper tracks seen values up to the configured cap and maps excess values to `"other"` while emitting one `telemetry.label_cap.reached` warning.

## Usage by repository

Repositories form an open set: an operator adds, renames, or archives repositories over time, and agents can work on ad-hoc folders or forks. Putting `vcs.repository.name` on a metric label violates `observability-008` and creates unbounded series across `(repository, model, profile)`.

On `main`, `internal/modules/models/` has no `model_requests` table yet, and `agent_launches` (`internal/modules/agents/internal/store/migrate/sqlite/20261231034000_create_agent_launches.sql`) doesn't store indexed repository or token-count columns (only the raw `request` JSON blob).

`observability-008` and `observability-009` settle the label: `vcs.repository.name` **never** appears on a metric. afakt answers usage by repository in two other places (planned):

1. **Database records (primary for totals and spend):** the LLM gateway design already keeps a record of each model request. `models` links it to `afakt.agent_launch.id` with exact token counts from the [usage tap](semantic-conventions.md#token-counts-from-the-gateways-usage-tap), model, and profile, and `agent_launches` stores the launch's repository identifier (when the workspace has one). Queries for “tokens used per repository this week” join those tables without adding metric series.
2. **Spans and log events (for debugging and triage, planned):** `vcs.repository.name` appears on workspace hydration, diff, archive, and launch summary spans and log events, so trace and log searches can filter by repository.

## Where IDs go: resource versus record attributes

Stores such as Loki turn OpenTelemetry Protocol (OTLP) **resource attributes** into indexed stream labels, and metrics stores promote them onto every series. Putting a workload ID, launch ID, or `trace_id` on a resource splits every run into separate log streams and explodes index size.

**Rule (carrying forward earlier design):**

- **Resource attributes contain only stable, low-cardinality process identity** (`service.name`, `service.version`, `deployment.environment.name`, `os.type`, `host.arch`, plus `service.instance.id` on long-lived services only). Ephemeral processes (`afakt-workload`, command-line tool runs) omit `service.instance.id` so each run doesn't create a new resource stream.
- **Record and span attributes contain all afakt IDs** (`afakt.project.id`, `afakt.agent.id`, `afakt.agent_launch.id`, `afakt.agent_session.id`, `afakt.workload.id`, `afakt.workload.instance.id`, `afakt.worker.id`, `afakt.secret.id`, and `afakt.record.id`). Log stores index these as structured metadata rather than stream labels (`observability-002`).

[Attributes on every record](signals.md#attributes-on-every-record) lists the canonical tables for both resource and common record attributes.

## What one trace is

- **For an API or command-line tool request:** one trace starts at the command-line tool or at the server's HTTP boundary (continuing a validated inbound `traceparent` when present, per W3C Trace Context) and spans the synchronous request along with its database and outbound HTTP calls.
- **For an agent run:** an agent run can last hours, while the SDK exports spans only on completion and [How afakt records telemetry](../../engineering/architecture/observability/instrumentation.md#spans) caps spans at minutes. Because of that, **one agent run isn't one hours-long span tree.** Instead, a run consists of short **phase traces** (admission, workload creation, placement and startup, individual model requests, individual egress or exec calls, teardown, and server collection), each carrying `afakt.agent_launch.id` and linked through OpenTelemetry **Span Links** (`trace.WithLinks`) back to the launch's durable root `SpanContext`. [Span tree of a run](span-tree.md#solving-long-running-work) details every phase.
- **For background work and schedules:** a schedule run or recovery sweep starts its own trace. When a triggering trace exists, the new trace links back to it.

## Sampling

**All afakt components use 100% head sampling (`AlwaysOn`).**

afakt serves one operator running tens to hundreds of agent launches per day, not millions of public requests per second. Head-sampling traces down to a percentage risks dropping the one failed run that triggered an alarm or broke a build.

- Every afakt SDK configures `trace.AlwaysSample()` (planned).
- Neither `afakt-server`, `afakt-worker`, `afakt-workload`, nor `afakt` runs head sampling (planned).
- If a collector ever faces overload or disk pressure, its planned shedding policy drops **harness debug logs first** and **never** drops server error logs or failed launch spans before shedding verbose harness output. Detailed collector shedding rules belong to the collector configuration outside this RFC.

## Span events or log events

OpenTelemetry has moved to deprecate the Span Event API (`Span.AddEvent`, `Span.RecordException`) in favor of structured log-based events emitted through the Logs API with an `EventName` field and correlated to the active span through `TraceId` and `SpanId`.

**Source check against pinned Go OpenTelemetry (`go.opentelemetry.io/otel v1.48.0`):**

- `vendor/go.opentelemetry.io/otel/trace/span.go` still declares `AddEvent` and `RecordError` on `trace.Span` without deprecation notices yet.
- `vendor/go.opentelemetry.io/otel/log/record.go` already provides `Record.EventName()` and `Record.SetEventName(string)`.
- `internal/platform/retry/telemetry_test.go` on `main` already asserts `len(span.Events) == 0`.

**afakt doesn't emit Span Events.**

- Code in afakt never calls `span.AddEvent` or `span.RecordError`.
- Every point-in-time occurrence (state transitions, retries, session reconnects, denials, errors) emits as a **structured log event** through `slog` -> `otelslog` (or `telemetry.Scope.Event`, which writes a fixed event name attribute and fixed message and sets `EventName` on the OTLP log record).
- Log events stream out at once while a long operation is still running, whereas span events sit buffered inside the span until it ends and vanish if the process crashes.
- Error recording on spans sets `span.SetStatus(codes.Error, errorType)` and the `error.type` span attribute (`observability-013`), paired with one structured `error` log event where code handles the error (`observability-011`).

## Histogram buckets or exponential histograms

Durations in afakt span six orders from milliseconds to hours. HTTP handlers finish in milliseconds, virtual machine (VM) boots and workspace setup take seconds to minutes, and agent launches can run for hours.

OpenTelemetry offers two histogram encodings:

| Aspect | Explicit bucket boundaries | Exponential (native) histograms |
| --- | --- | --- |
| Precision across ms to hours | Good when grouped into purpose-built bucket profiles | Uniform relative precision across any range without tuning |
| Store compatibility | Works everywhere (Prometheus, Mimir, VictoriaMetrics, SQL roll-ups) with zero backend settings | Requires native histogram ingestion enabled in Mimir or Prometheus, and embedded store support varies |
| Series count | `buckets + 2` series per label set | 1 native histogram series per label set |

On `main`, `internal/platform/retry/telemetry.go` uses 16 explicit boundaries spanning `0.01s` to `21600s` (6 hours), and `vendor/go.opentelemetry.io/otel/semconv/v1.43.0/httpconv/metric.go` advises 14 explicit boundaries spanning `0.005s` to `10s` for HTTP durations.

**afakt declares explicit bucket boundaries** in three standard bucket profiles in `internal/platform/telemetry`:

| Profile | Used for | Boundaries (seconds) | Bucket count |
| --- | --- | --- | --- |
| `ShortBuckets` | HTTP server and client routes (including `api/guest/v1`), database queries, identity checks | `0.005, 0.01, 0.025, 0.05, 0.075, 0.1, 0.25, 0.5, 0.75, 1, 2.5, 5, 7.5, 10` | 14 |
| `MediumBuckets` | VM boot, image pull, workspace hydrate/diff, model inference duration, and time to first chunk | `0.1, 0.25, 0.5, 1, 2.5, 5, 10, 30, 60, 120, 300, 600` | 12 |
| `LongBuckets` | Outbound calls with retries (`afakt.call.duration`), agent launch total duration, workspace image builds | `0.01, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10, 30, 60, 120, 300, 900, 3600, 21600` | 16 |

`ShortBuckets` matches all 14 OpenTelemetry HTTP-advised boundaries from `httpconv/metric.go` verbatim. Because `internal/platform/telemetry` constructs every metric, switching to exponential histograms later requires only adding an SDK View in one place once the hosted and embedded stores support native histograms cleanly.

## Preventing unlisted names in code

Documentation drifts when code can pass arbitrary strings to `tracer.Start`, `meter.Int64Counter`, or `slog.InfoContext`. These planned controls prevent unlisted names from reaching `main`:

1. **No raw OpenTelemetry calls outside `internal/platform/telemetry` (planned).** `depguard` blocks `go.opentelemetry.io/otel/...` everywhere else in the RFC-0018 tree (and repo-wide once legacy `internal/support/` retires), so code can't invent a span or metric directly.
2. **Typed declarations in `internal/modules/<area>/telemetry/` (planned).** Each span, metric, log event, and custom attribute is a typed value defined in the module's `telemetry` package and returned by `All()`. Because `telemetry.Scope` accepts only registered handles and metric labels require closed-set enum types, a bare `string` doesn't compile.
3. **Catalog parity test (`//docs:telemetry_test`, planned).** A test compares the Go `All()` declarations from every module against the CUE-validated YAML signal records under `docs/src/telemetry/`. Adding a span, metric, log event, or attribute in Go without its matching YAML record (or keeping a `built` record after removing its Go handle) fails CI.

These controls cover afakt's own names. A harness chooses the names in its own telemetry. In its log records and spans, [a name that nothing lists passes](#what-passes-from-a-harness), within the [limits of the intake](#untrusted-telemetry-from-a-workload).

## What's never recorded

Following `observability-010`, `observability-018`, and `go-observability-003`, these never appear in any log record, span attribute, or metric label of afakt's own telemetry. For a harness's telemetry, see [what passes from a harness](#what-passes-from-a-harness).

- **Secrets and credentials.** API keys, OAuth tokens, session cookies, SPIFFE private keys, raw JSON Web Token (JWT) SVID bearer strings, webhook signing secrets, SSH private keys, keychain passwords, and placeholders that look like secrets all stay out.
- **Request and response bodies.** Exclude HTTP bodies and guest payloads with file bytes or `stdinContent`. Also exclude model prompts, completions, tool arguments, and tool outputs (except explicit opt-in harness content described in [Semantic conventions](semantic-conventions.md#tokens-and-harness-telemetry)).
- **Signature and auth headers:** `Authorization`, `Cookie`, `x-api-key`, `x-goog-api-key`, `X-Hub-Signature-256`, and `OTEL_EXPORTER_OTLP_HEADERS`.
- **Raw arguments, raw configuration, and private paths:** `os.Args`, unvalidated flag values, full host paths containing user home directories (log only paths relative to afakt's data folder), and raw third-party error messages (which can leak tokens or prompt text).
- **Unchecked input values:** afakt records flags, arguments, settings, and request fields only after validation and only in the form their type permits ([values of flags and arguments](../../engineering/architecture/observability/instrumentation.md#values-of-flags-and-arguments)).

### What passes from a harness

afakt's own telemetry follows the list above. Code defines its names, and afakt excludes raw error text from third parties. For harness telemetry, the proposal changes [`observability-017`](../../../../../rules/engineering/observability.yaml#observability-017) and [`observability-010`](../../../../../rules/engineering/observability.yaml#observability-010).

- **A field that nothing lists passes** in a log record or a span, and so does the text of the harness's errors, after a filter for secrets.
- **The intake removes secrets, signature headers, and request and response bodies.** It also removes prompts and tool content unless `telemetry_content` is `include` (planned). The intake uses patterns and names to find this content. Error text or an unlisted field can still contain part of a request or a path, header, or secret that the intake misses.
- **Metric labels still use closed sets.** The proposed wording of `observability-017` also limits metrics and resource attributes to known names and values.

The [proposal on harness telemetry](https://github.com/tbhb-dev/afakt/pull/3514) states the new wording of both rules. Its build puts that wording into the rules file.

## Untrusted telemetry from a workload

A guest virtual machine is hostile ([RFC-0019](../0019-workload-trust-boundary/index.md)). Planned telemetry from inside a guest (guest disk stats in `GET /v1/health`, guest logs, and each harness's own [telemetry](semantic-conventions.md#harness-telemetry)) follows [`observability-017`](../../../../../rules/engineering/observability.yaml#observability-017). That rule [changes for a harness's telemetry](#what-passes-from-a-harness). The path of that telemetry, the proof of its sender, and the lists of what the intake removes have a [proposal of their own](https://github.com/tbhb-dev/afakt/pull/3514).

1. **Identity comes from the host (planned).** The host side stamps `afakt.workload.id` and `afakt.workload.instance.id` (plus `afakt.agent.id` and `afakt.agent_launch.id` via server lookup). Planned intake drops any `afakt.*` or `service.name` claim sent by the guest. For guest disk stats and guest logs, the supervisor, worker, or server workload API authenticates the connection through SPIFFE ([RFC-0023](../0023-spiffe-identities/index.md)).
2. **The intake drops what it doesn't accept (planned).** In a harness's log records and spans, [a field that nothing lists and the text of an error pass](#what-passes-from-a-harness). Metrics and resource attributes take only known names and values, and the guest's disk stats and logs, which are afakt's own, keep to the names listed in code. The intake counts what it drops in `afakt.telemetry.workload.rejected`, and takes identifiers, such as a harness session ID, off metric data points (`observability-009`).
3. **Hard quotas per workload instance (planned).** The intake limits size, rate, attribute counts, string length, and distinct metric series. It counts what goes over a limit in `afakt.telemetry.workload.rejected`. For a harness's telemetry, the proposal on harness telemetry says how it enforces each limit.
4. **Content omitted by default (planned).** Prompts, completions, and tool arguments stay out unless the agent profile sets `telemetry_content: include`. The intake knows them by name, so error text and a field that nothing lists can still have a part of them.
5. **Recovery ignores workload telemetry.** Fault detectors, alarm escalations, quarantine latches, and automated recovery never read untrusted workload telemetry.
