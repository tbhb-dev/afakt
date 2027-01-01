---
type: RFC Page
title: Design rules for traces, logs, and metrics
description: The questions telemetry answers, cardinality budgets, resource versus record attributes, linked traces, sampling, log events, histogram buckets, unlisted-name checks, and untrusted workload telemetry.
x-afakt-id: 01mb7zaq6efe59s3w8evjjg068
generated:
  by: antigravity/gemini
  at: "2027-01-01T06:35:00Z"
x-afakt-relations:
  part-of: [index.md]
tags: [observability, opentelemetry]
sidebar: {label: Design rules, order: 1}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Design rules for traces, logs, and metrics

## Questions telemetry answers

Every span, log event, and metric in afakt must specify one of these six questions. Authors don't add signals that serve none of them.

| ID | Question | Primary signals |
| --- | --- | --- |
| Q1 | Why did a run fail or never start? | Traces, error and warn log events, outcome counters |
| Q2 | Where's a run now? | Lifecycle log events, active gauges, queue-age gauge |
| Q3 | Where did the time go? | Phase spans, duration histograms |
| Q4 | What token volume did a model and account use? | Model gateway spans, `gen_ai.client.token.usage`, durable database request records |
| Q5 | Is a server or worker unhealthy or filling up? | Disk, memory, slot, queue, and drop gauges, plus detector log events |
| Q6 | What happened to a request? | HTTP and RPC request spans, completion log lines, `Afakt-Trace-Id` |

**Not a telemetry question: what did the agent say or do?** The session transcript (stored per session in JetStream, with prompt and answer records in the database) answers that. Telemetry never duplicates prompts, model replies, or tool output, except when an operator opts into harness content telemetry later.

**Not telemetry: fault reports and audit records.** Both go to their own durable stores (`observability-016`). They record `trace_id` so an operator or an agent dispatched on an alarm can jump straight to the matching spans and logs.

## What may be a metric label

Rule [`observability-008`](../../../../../rules/engineering/observability.yaml#observability-008) requires every metric label value to come from a closed set stated in code, and [`observability-009`](../../../../../rules/engineering/observability.yaml#observability-009) keeps identifiers out of metric labels.

### Allowed versus forbidden labels

| Category | Allowed on metrics? | Examples |
| --- | --- | --- |
| Closed enums declared in Go | Yes | `afakt.harness`, `afakt.launch.outcome`, `afakt.hypervisor`, `afakt.workload.disk.role`, `afakt.egress.deny_reason`, `error.type` (fault slugs and error codes) |
| Matched HTTP or RPC route templates | Yes | `http.route` (matched pattern only, never raw URL path), `http.request.method`, `http.response.status_code`, `rpc.method` |
| Small operator-configured sets with a hard cap (proposed) | Only with explicit cap | `afakt.llm.profile` (capped at 32 profiles), `afakt.worker.name` (capped at 32 workers, with overflow mapped to `other`) |
| Bounded model provider and model identifiers (proposed) | Only with allowlist or cap | `gen_ai.provider.name` (3 values), `gen_ai.response.model` (capped at 64 distinct models per server, with overflow mapped to `other`) |
| Any per-resource or per-run identifier | **Never** | `afakt.agent.id`, `afakt.agent_launch.id`, `afakt.agent_session.id`, `afakt.workload.id`, `afakt.workload.instance.id`, `afakt.secret.id`, `trace_id`, `jsonrpc.request.id` |
| Open-ended user or external names | **Never** | `vcs.repository.name`, branch names, container image digests, file paths, hostnames of arbitrary egress destinations, `afakt.call.subject` |

**Settling the earlier `afakt-workload` clash.** Earlier design notes had `afakt-workload` stamp `afakt.workload.id`, `afakt.agent.id`, and `afakt.agent_launch.id` onto every span, metric, and log line, and proposed an “in-flight requests per launch” gateway metric. That violates `observability-009` because every launch would create permanent time series. In this design, those IDs appear on **spans and log records only**, and never on metric labels. The gateway measures in-flight model requests per `(gen_ai.provider.name, afakt.llm.credential_source)`.

### Series budget per metric

Each metric in an area's `observability.md` and YAML record states its upper series bound, computed as the product of its label value counts (with explicit-bucket histograms also noting expanded Prometheus series):

- **Label combinations per metric:** at most **500** active label combinations per process unless the RFC or area page justifies an exception.
- **Total series per histogram:** limit histogram label combinations (typically under **100**), because each explicit-bucket histogram expands to `buckets + 2` time series per label combination in Prometheus-compatible stores.
- **Overflow bucket (`other`) for capped sets:** for operator-managed sets (`afakt.llm.profile`, `gen_ai.response.model`, `afakt.worker.name`), the shared wrapper tracks seen values up to the cap and maps excess values to `"other"` while logging one `warn` event. That guarantees a hard upper bound even if a provider returns unexpected model version strings.

## Usage by repository

Repositories form an open set: an operator adds, renames, or archives repositories over time, and agents can work on ad-hoc folders or forks. Putting `vcs.repository.name` on a metric label violates `observability-008` and creates unbounded series across `(repository, model, profile, token_type)`.

**Proposal:** `vcs.repository.name` **never** appears on a metric label. afakt records it in two places instead:

1. **Database records (primary for totals and spend).** `agent_launches` and `model_requests` store the launch's repository (when the workspace has one) alongside exact token counts, model, and profile. Queries for “tokens used per repository this week” read the database, which keeps exact lossless rows for every repository.
2. **Spans and log events (for debugging and triage).** `vcs.repository.name` is an attribute on workspace hydration, diff, archive, and launch summary spans and log events, so trace and log searches can filter by repository without inflating metric cardinality.

## Where IDs go: resource versus record attributes

Stores such as Loki turn OpenTelemetry Protocol (OTLP) **resource attributes** into indexed stream labels, and metrics stores promote them onto every series. Putting a workload ID, launch ID, or `trace_id` on a resource splits every run into separate log streams and explodes index size.

**Rule (proposed, carrying forward earlier design):**

- **Resource attributes contain only stable, low-cardinality process identity:**
  - `service.name` (required on all signals, `observability-006`): `afakt-server`, `afakt-worker`, `afakt-workload`, `afakt-workload-proxy`, `afakt-watchdog`, `afakt`, `af`, `afakt-web`.
  - `service.version`: binary release version (or `dev`).
  - `deployment.environment.name` (required on logs, `observability-006`, set on all signals): operator-chosen environment name (such as `prod` or `dev`).
  - `os.type` (`linux`, `darwin`, `windows`) and `host.arch` (`amd64`, `arm64`).
  - `service.instance.id`: set **only** on long-lived services (`afakt-server`, `afakt-worker`, `afakt-watchdog`), where the count equals running servers and workers. **Omitted** on ephemeral per-instance processes (`afakt-workload`, `afakt-workload-proxy`) and command-line tool runs (`afakt`, `af`) so each run doesn't create a new resource stream.
- **Record and span attributes contain all afakt IDs:** `afakt.project.id`, `afakt.agent.id`, `afakt.agent_launch.id`, `afakt.agent_session.id`, `afakt.workload.id`, `afakt.workload.instance.id`, `afakt.worker.id`, `afakt.secret.id`, and `afakt.record.id`. Log stores index these as structured metadata rather than stream labels (`observability-002`).

## What one trace is

- **For an API or command-line tool request:** one trace starts at the command-line tool or at the server's HTTP boundary (continuing a validated inbound `traceparent` when present, per W3C Trace Context) and spans the synchronous request along with its database and outbound RPC calls.
- **For an agent run:** an agent run can last hours, while the SDK exports spans only on completion and [How afakt records telemetry](../../engineering/architecture/observability/instrumentation.md#spans) caps spans at minutes. Because of that, **one agent run isn't one hours-long span tree.** Instead, a run consists of short **phase traces** (admission, placement and startup, individual model requests, individual egress or exec calls, and collection and teardown), each carrying `afakt.agent_launch.id` and linked through OpenTelemetry **Span Links** (`trace.WithLinks`) back to the launch's durable root `SpanContext`. [Span tree of a run](span-tree.md#solving-long-running-work) details every phase.
- **For background work and schedules:** a schedule run or recovery sweep starts its own trace. When a triggering trace exists, the new trace links back to it.

## Sampling

**Proposal: 100% head sampling (`AlwaysOn`) for all afakt components.**

afakt serves one operator running tens to hundreds of agent launches per day, not millions of public requests per second. Head-sampling traces down to a percentage risks dropping the one failed run that triggered an alarm or broke a build.

- Every afakt SDK configures `trace.AlwaysSample()`.
- Neither `afakt-server`, `afakt-worker`, `afakt-workload`, `afakt-workload-proxy`, nor `afakt` runs head sampling.
- If a collector ever faces overload or disk pressure, it sheds **harness debug logs first** and **never** drops server error logs or failed launch spans before shedding verbose harness output. Detailed collector shedding rules belong to the collector configuration outside this RFC.

## Span events or log events

OpenTelemetry has moved to deprecate the Span Event API (`Span.AddEvent`, `Span.RecordException`) in favor of structured log-based events emitted through the Logs API with an `EventName` field and correlated to the active span through `TraceId` and `SpanId`.

**Source check against pinned Go OpenTelemetry (`go.opentelemetry.io/otel v1.48.0`):**

- `vendor/go.opentelemetry.io/otel/trace/span.go` still declares `AddEvent` and `RecordError` on `trace.Span` without deprecation notices yet.
- `vendor/go.opentelemetry.io/otel/log/record.go` already provides `Record.EventName()` and `Record.SetEventName(string)`.
- `internal/platform/retry/telemetry_test.go` on `main` already asserts `len(span.Events) == 0`.

**Proposal: afakt doesn't emit Span Events.**

- Code in afakt never calls `span.AddEvent` or `span.RecordError`.
- Every point-in-time occurrence (state transitions, retries, session reconnects, denials, errors) emits as a **structured log event** through `slog` -> `otelslog` (or `telemetry.Scope.Event`, which writes a fixed event name attribute and sets `EventName` on the OTLP log record).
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

On `main`, `internal/platform/retry/telemetry.go` already uses explicit bucket boundaries spanning `0.01s` to `21600s` (6 hours), and `vendor/go.opentelemetry.io/otel/semconv/v1.43.0/httpconv/metric.go` advises explicit boundaries spanning `0.005s` to `10s` for HTTP durations.

**Proposal:** declare explicit bucket boundaries using **three standard bucket profiles** in `internal/platform/telemetry`:

| Profile | Used for | Boundaries (seconds) | Bucket count |
| --- | --- | --- | --- |
| `ShortBuckets` | HTTP routes, RPC calls, database queries, identity checks | `0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10` | 11 |
| `MediumBuckets` | VM boot, image pull, workspace hydrate/diff, model request duration and Time to First Token (TTFT) | `0.1, 0.25, 0.5, 1, 2.5, 5, 10, 30, 60, 120, 300, 600` | 12 |
| `LongBuckets` | Outbound calls with retries (`afakt.call.duration`), agent launch total duration, workspace image builds | `0.01, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10, 30, 60, 120, 300, 900, 3600, 21600` | 16 |

Because `internal/platform/telemetry` constructs every metric, switching to exponential histograms later requires only adding an SDK View in one place once the hosted and embedded stores support native histograms cleanly.

## Preventing unlisted names in code

Documentation drifts when code can pass arbitrary strings to `tracer.Start`, `meter.Int64Counter`, or `slog.InfoContext`. These controls prevent unlisted names from reaching `main`:

1. **No raw OpenTelemetry calls outside `internal/platform/telemetry`.** `depguard` blocks `go.opentelemetry.io/otel/...` everywhere else. Code can't invent a span or metric directly.
2. **Typed declarations in `internal/modules/<area>/telemetry/`.** Every span, metric, log event, and custom attribute is a typed value declared in the module's `telemetry` package and returned by `All()`. `telemetry.Scope` accepts only registered handles, and metric label setters accept only closed-set enum types, so a bare `string` doesn't compile.
3. **Catalog parity test (`//docs:telemetry_test`).** A test compares the Go `All()` declarations from every module against the CUE-validated YAML signal records under `docs/src/telemetry/`. Adding a span, metric, log event, or attribute in Go without its matching YAML record (or keeping a `built` record after removing its Go handle) fails CI.

## What's never recorded

Following `observability-010`, `observability-018`, and `go-observability-003`, these never appear in any log record, span attribute, or metric label:

- **Secrets and credentials.** API keys, OAuth tokens, session cookies, SPIFFE private keys, raw JSON Web Token (JWT) SVID bearer strings, webhook signing secrets, SSH private keys, keychain passwords, and placeholders that look like secrets all stay out.
- **Request and response bodies:** HTTP bodies, JSON-RPC payloads carrying file bytes or `stdinContent`, model request prompts, model completions, tool arguments, and tool outputs (except explicit opt-in harness content described in [Semantic conventions](semantic-conventions.md#tokens-and-harness-telemetry)).
- **Signature and auth headers:** `Authorization`, `Cookie`, `x-api-key`, `x-goog-api-key`, `X-Hub-Signature-256`, and `OTEL_EXPORTER_OTLP_HEADERS`.
- **Raw arguments, raw configuration, and private paths:** `os.Args`, unvalidated flag values, full host paths containing user home directories (log only paths relative to afakt's data folder), and raw third-party error messages (which can leak tokens or prompt text).
- **Unchecked input values:** afakt records flags, arguments, settings, and request fields only after validation and only in the form their type permits ([values of flags and arguments](../../engineering/architecture/observability/instrumentation.md#values-of-flags-and-arguments)).

## Untrusted telemetry from a workload

A guest virtual machine is hostile ([RFC-0019](../0019-workload-trust-boundary/index.md)). Any telemetry from inside a guest (whether from a future harness OTLP exporter or from guest task stderr) follows [`observability-017`](../../../../../rules/engineering/observability.yaml#observability-017):

1. **Identity comes from the host.** The worker or server workload API authenticates the connection through SPIFFE ([RFC-0023](../0023-spiffe-identities/index.md)) and stamps `afakt.workload.id` and `afakt.workload.instance.id` (plus `afakt.agent.id` and `afakt.agent_launch.id` via server lookup). Intake drops any `afakt.*` or `service.name` claim sent by the guest.
2. **Allowlist of fields and instruments.** Intake accepts only documented GenAI and harness attributes. It drops unknown attributes, custom metric names, and arbitrary resource labels, counting them in `afakt.telemetry.workload.rejected`.
3. **Hard quotas per workload instance.** Intake caps the byte size of each batch and the rate of records per second, along with attribute counts, string length, and distinct metric series. Exceeding a cap drops excess records and increments `afakt.telemetry.workload.rejected`.
4. **Content omitted by default.** Prompts, completions, and tool arguments stay out unless the agent profile sets `telemetry_content: include`.
5. **Recovery ignores workload telemetry.** Fault detectors, alarm escalations, quarantine latches, and automated recovery never read untrusted workload telemetry.
