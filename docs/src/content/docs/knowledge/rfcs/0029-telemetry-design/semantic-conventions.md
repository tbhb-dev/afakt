---
type: RFC Page
title: OpenTelemetry semantic conventions and custom attributes
description: Standard OpenTelemetry attributes and metrics pinned to semantic conventions v1.45.0 and semantic-conventions-genai v0.1.0, custom afakt.* attributes with reasons, token counting, and deferred harness telemetry.
x-afakt-id: 01mb7zaq6ffess6fn0amdb5a52
generated:
  by: antigravity/gemini
  at: "2027-01-01T08:00:00Z"
x-afakt-relations:
  part-of: [index.md]
tags: [observability, opentelemetry]
sidebar: {label: Semantic conventions, order: 2}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# OpenTelemetry semantic conventions and custom attributes

Rule [`observability-007`](../../../../../rules/engineering/observability.yaml#observability-007) requires afakt to take names from the OpenTelemetry semantic conventions first and add a dotted `afakt.*` name only when no standard convention fits. Placement rules for resources, spans, logs, and metric labels live in [Design rules](design-rules.md#what-may-be-a-metric-label).

## Pinned sources read

This section checks every standard name and stability status against these pinned sources:

- **Core semantic conventions (`semconv/v1.45.0`):** `go.mod` pins `go.opentelemetry.io/otel v1.48.0`, whose newest bundled semantic convention package is `go.opentelemetry.io/otel/semconv/v1.45.0` (`SchemaURL = "https://opentelemetry.io/schemas/1.45.0"`). This page verifies attributes and SDK metrics directly in `vendor/go.opentelemetry.io/otel/semconv/v1.45.0/attribute_group.go`, `MIGRATION.md`, and `otelconv/metric.go`, plus `vendor/go.opentelemetry.io/otel/semconv/v1.43.0/httpconv/metric.go` for HTTP metric helpers. Upstream `open-telemetry/semantic-conventions v1.45.0` (`docs/db/database-metrics.md`) confirms `db.client.operation.duration` stability, because `dbconv` isn't vendored yet.
- **GenAI semantic conventions (`v0.1.0`):** generative AI conventions moved out of the core repository into `open-telemetry/semantic-conventions-genai`. Names and statuses below match release **`v0.1.0`** (which depends on core `v1.45.0`), verified in `CHANGELOG.md`, `docs/gen-ai/gen-ai-token-metrics.md`, `docs/gen-ai/client-inference.md`, `docs/gen-ai/client-invoke-agent.md`, `docs/gen-ai/execute-tool.md`, `docs/gen-ai/gen-ai-agent-spans.md`, and `docs/registry/attributes/gen-ai.md`.

## Standard attributes (`semconv/v1.45.0`)

| Attribute | Stability (`v1.45.0`) | Where used | afakt usage |
| --- | --- | --- | --- |
| `service.name` | Stable | Resource (all signals) | Fixed program name (see [Signals](signals.md#attributes-on-every-record)) |
| `service.version` | Stable | Resource (all signals) | Release version or `dev` |
| `service.instance.id` | Stable | Resource (long-lived services only) | Server or worker instance ID, omitted on ephemeral supervisors and command-line tool runs |
| `deployment.environment.name` | Stable | Resource (all signals, required on logs) | Environment name (such as `prod` or `dev`) |
| `os.type` | Development | Resource | `linux`, `darwin`, or `windows` |
| `host.arch` | Development | Resource | `amd64` or `arm64` |
| `http.request.method` | Stable | HTTP spans, HTTP metrics | Standard HTTP method (`GET`, `POST`, `DELETE`) |
| `http.route` | Stable | HTTP server and `api/guest/v1` spans and metrics | Matched route pattern (never raw request path) |
| `http.response.status_code` | Stable | HTTP spans and metrics | Numeric HTTP status code |
| `server.address` | Stable | HTTP client and egress spans | Destination host or service name (never credentials) |
| `server.port` | Stable | HTTP client and egress spans | Destination port |
| `url.scheme` | Stable | HTTP spans | `http` or `https` |
| `network.protocol.version` | Stable | HTTP spans | `1.1` or `2` |
| `network.io.direction` | `Release_Candidate` | Egress byte counter | `transmit` or `receive` |
| `error.type` | Stable | Spans, logs, metrics | Fault slug (from `internal/modules/faults`) or bounded error code, or `"failure"` when unnamed, never raw error text |
| `db.system.name` | Stable | Database spans and metrics | `"sqlite"` or `"postgresql"` |
| `db.operation.name` | Stable | Database spans and metrics | Bounded SQL verb (`SELECT`, `INSERT`, `UPDATE`, `DELETE`, `TX`) |
| `db.collection.name` | Stable | Database spans and metrics | Table name from the module's migrations |
| `container.name` | Development | Workload container spans and logs | Spec container name (`main`, init, or sidecar name) |
| `container.id` | Stable | Workload container spans and logs only | `containerd` container ID (never a metric label) |
| `container.image.name` | Stable | Image pull and container spans only | Image repository without digest or credentials |
| `container.runtime.name` | Development | Container lifecycle spans | `"containerd"` |
| `process.exit.code` | `Release_Candidate` | Container exit and command-line tool spans and logs | Numeric exit status |
| `process.args_count` | `Release_Candidate` | Command and exec spans | Argument count (never raw `argv`) |
| `vcs.provider.name` | `Release_Candidate` | Workspace and forge spans and metrics | Bounded forge kind (`github`) |
| `vcs.repository.name` | `Release_Candidate` | Workspace and launch spans and logs only | Repository identifier, **never** a metric label |
| `vcs.ref.head.name` | `Release_Candidate` | Workspace spans and logs only | Checked-out branch or ref name, **never** a metric label |
| `vcs.ref.head.revision` | `Release_Candidate` | Workspace spans and logs only | Full commit SHA, **never** a metric label |
| `tls.protocol.version` | Development | Link and proxy connection logs and spans | Negotiated Transport Layer Security (TLS) version (`1.3`) |
| `tls.curve` | Development | Link and proxy connection logs and spans | Negotiated key-exchange group (such as `X25519MLKEM768` or `X25519`) |
| `dns.question.name` | Development | Proxy DNS spans and logs only | Queried domain name, **never** a metric label |
| `system.filesystem.mountpoint` | `Release_Candidate` | Host disk gauges | Bounded disk role path or mount class |
| `system.filesystem.state` | `Release_Candidate` | Host and guest disk gauges | `used` or `free` |
| `system.memory.state` | Development | Host memory gauges | `used` or `available` (`v1.45.0` removed `free`. Linux uses `MemAvailable`) |
| `otel.event.name` | Stable | Log events (also OpenTelemetry Protocol (OTLP) `EventName`) | Fixed dotted event name |

Notes from `vendor/go.opentelemetry.io/otel/semconv/v1.45.0/MIGRATION.md` and RFC-0018:

- **No JSON-RPC attributes for `api/guest/v1`:** approved [RFC-0018](../0018-module-layout/api.md#the-guest) makes `api/guest/v1` an ordinary HTTP API (already implemented in `internal/httpapi/guest` and `internal/guestclient`), so guest control calls use the HTTP attributes above rather than `rpc.*` or `jsonrpc.*`. Legacy architecture text (`vm-control-api.md`) still describes JSON-RPC. If afakt adds gRPC or other RPC instrumentation later, `v1.45.0` stabilizes `rpc.system.name`, `rpc.method`, and `rpc.status_code` (renamed from `rpc.response.status_code`).
- **`system.memory.state`:** `v1.45.0` removed `free`, `buffers`, and `cached`. afakt reports `used` and `available`.
- **`messaging.system.name`:** `v1.45.0` renamed `messaging.system` to `messaging.system.name` (`Development`). Future spans for the NATS event bus use `messaging.system.name = "nats"`.

## Standard metrics (`semconv/v1.45.0` and `otelconv`)

| Metric | Instrument | Unit | Stability | Usage in afakt |
| --- | --- | --- | --- | --- |
| `http.server.request.duration` | Float64Histogram (`ShortBuckets`) | `s` | Stable | Every HTTP server route (`REST`, `worker/v1`, `workload/v1`, `admin`) |
| `http.server.active_requests` | Int64UpDownCounter | `{request}` | Development | Active requests per server listener and route |
| `http.client.request.duration` | Float64Histogram (`ShortBuckets`) | `s` | Stable | Outbound HTTP client calls (GitHub API, worker-to-server, supervisor-to-server, and `api/guest/v1` calls from `internal/guestclient`) |
| `db.client.operation.duration` | Float64Histogram (`ShortBuckets`) | `s` | Stable | SQLite and PostgreSQL operations in `internal/platform/database` |
| `otel.sdk.exporter.{span,log,metric_data_point}.exported` | Int64Counter | `{span}` / `{log_record}` / `{data_point}` | Development | Go SDK export health from `semconv/v1.45.0/otelconv` |
| `otel.sdk.processor.{span,log}.queue.size` | Int64ObservableUpDownCounter | `{span}` / `{log_record}` | Development | Go SDK queue saturation from `semconv/v1.45.0/otelconv` |

**Go SDK self-observability opt-in:** in `go.opentelemetry.io/otel v1.48.0`, all `otel.sdk.*` metrics are experimental and off by default (`vendor/go.opentelemetry.io/otel/sdk/internal/x/README.md`). Emitting them requires setting `OTEL_GO_X_OBSERVABILITY=true` in the process environment. [Production telemetry settings](module-wiring.md#production-telemetry-settings) proposes turning that flag on in production, while the planned `internal/platform/telemetry` runtime also tracks `afakt.telemetry.dropped` directly so `telemetry-lost` doesn't depend on an experimental SDK flag.

## GenAI semantic conventions (`semantic-conventions-genai v0.1.0`)

Because `gen_ai.*` names live in `open-telemetry/semantic-conventions-genai` rather than `semconv/v1.45.0`, this proposal declares typed constants matching `v0.1.0` in `internal/platform/telemetry` (planned) until a Go semantic-conventions package exports them. Every `gen_ai.*` item stays in `Development`. If upstream renames one before stability, afakt updates the name everywhere in one change (`changes-001`).

Release `v0.1.0` replaced `gen_ai.client.token.usage` and `gen_ai.token.type` with dedicated per-token-kind counters (`gen_ai.client.inference.usage.*`) and per-operation histograms (`gen_ai.client.inference.operation.*`), and renamed `cache_creation` to `cache_write`. It also moved inference duration to `gen_ai.client.inference.duration` and named streaming first-chunk latency `gen_ai.client.inference.time_to_first_chunk`. All four `gen_ai.client.inference.usage.*` counters below require `gen_ai.operation.name`, `gen_ai.provider.name`, and `gen_ai.token.modality` in `v0.1.0`.

| Name | Kind | Status (`v0.1.0`) | Values and afakt usage |
| --- | --- | --- | --- |
| `gen_ai.operation.name` | Attribute (span, metric) | Development | Required on all four `gen_ai.client.inference.usage.*` counters and inference histograms. `chat` (Anthropic, OpenAI), `generate_content` (Gemini), and later `invoke_agent`, `execute_tool` for Agent Client Protocol (ACP) spans |
| `gen_ai.provider.name` | Attribute (span, metric) | Development | Canonical vendor values in `v0.1.0`: `anthropic` (`claude`, `anthropic-api-key`), `openai` (`codex`, `openai-api-key`), `gcp.gemini` (`agy`, `gemini-api-key`, or `gcp.gen_ai` if backend is unknown) |
| `gen_ai.token.modality` | Attribute (metric) | Development | Required on all four `gen_ai.client.inference.usage.*` counters in `v0.1.0`. Well-known values: `text`, `image`, `audio`, `unknown` (records `unknown` when a provider doesn't break down tokens by modality) |
| `gen_ai.request.model` | Attribute (span, log) | Development | Model requested by the harness (parsed from request metadata without logging prompt text) |
| `gen_ai.response.model` | Attribute (span, log, capped metric label) | Development | Actual model returned by the provider (capped at 16 distinct values on metrics, overflow mapped to `other`) |
| `gen_ai.usage.input_tokens` | Attribute (span, log) | Development | Total input tokens reported by the provider (**includes** cached input tokens) |
| `gen_ai.usage.output_tokens` | Attribute (span, log) | Development | Total output tokens reported by the provider (includes reasoning tokens) |
| `gen_ai.usage.cache_read.input_tokens` | Attribute (span, log) | Development | Input tokens served from a provider-managed cache (subset of `gen_ai.usage.input_tokens`) |
| `gen_ai.usage.cache_write.input_tokens` | Attribute (span, log) | Development | Input tokens written to a provider-managed cache (subset of `gen_ai.usage.input_tokens`, renamed from `cache_creation` in `v0.1.0`) |
| `gen_ai.response.time_to_first_chunk` | Attribute (span, log) | Development | Seconds from inference start to the first non-empty streaming chunk (streaming calls only) |
| `gen_ai.client.inference.usage.input_tokens` | Int64Counter (`{token}`) | Development | Total input tokens (including cached tokens) by `gen_ai.provider.name`, `gen_ai.operation.name`, `gen_ai.token.modality`, `gen_ai.response.model`, and `afakt.llm.profile` |
| `gen_ai.client.inference.usage.output_tokens` | Int64Counter (`{token}`) | Development | Total output tokens by `gen_ai.provider.name`, `gen_ai.operation.name`, `gen_ai.token.modality`, `gen_ai.response.model`, and `afakt.llm.profile` |
| `gen_ai.client.inference.usage.cache_read.input_tokens` | Int64Counter (`{token}`) | Development | Cached input tokens read (subset of `usage.input_tokens`) by `gen_ai.provider.name`, `gen_ai.operation.name`, `gen_ai.token.modality`, `gen_ai.response.model`, and `afakt.llm.profile` |
| `gen_ai.client.inference.usage.cache_write.input_tokens` | Int64Counter (`{token}`) | Development | Input tokens written to cache (subset of `usage.input_tokens`) by `gen_ai.provider.name`, `gen_ai.operation.name`, `gen_ai.token.modality`, `gen_ai.response.model`, and `afakt.llm.profile` |
| `gen_ai.client.inference.duration` | Float64Histogram (`MediumBuckets`, `s`) | Development | Total duration of an upstream model inference call in the `models` gateway |
| `gen_ai.client.inference.time_to_first_chunk` | Float64Histogram (`MediumBuckets`, `s`) | Development | Time from inference start to first streaming output chunk in the `models` gateway (omitted for non-streaming calls or calls with no chunk) |
| `gen_ai.agent.name` | Attribute (span, log, later) | Development | Agent profile name on deferred ACP spans |

**No double-counting of cached tokens:** per `v0.1.0`, `gen_ai.usage.input_tokens` and `gen_ai.client.inference.usage.input_tokens` already include both `cache_read` and `cache_write` tokens. Dashboards and roll-ups never add `input_tokens + cache_read + cache_write`. Uncached input tokens equal `input_tokens - cache_read - cache_write`.

## Custom `afakt.*` attributes

Only `afakt.call.*` exists on `main` today. This proposal adds the remaining `afakt.*` attributes below to fill concepts that no OpenTelemetry semantic convention defines. Identifiers use the uniform dotted form `afakt.<noun>.id`. On `main`, `internal/modules/agents/internal/app/launch_run.go` logs `"launch_id"`. Under this proposal, that moves to `afakt.agent_launch.id` with no alias (planned).

### Correlation identifiers (spans and logs only)

Per [Design rules](design-rules.md#where-ids-go-resource-versus-record-attributes), none of these goes on metric labels or resource attributes.

| Attribute | Type | Why no OTel convention fits |
| --- | --- | --- |
| `afakt.project.id` | string | afakt project TypeID |
| `afakt.agent.id` | string | afakt logical agent TypeID (owns one or more launches) |
| `afakt.agent_launch.id` | string | afakt single run TypeID (main process of one instance) |
| `afakt.agent_session.id` | string | afakt ACP conversation session TypeID |
| `afakt.workload.id` | string | afakt durable workload TypeID (survives across instances) |
| `afakt.workload.instance.id` | string | afakt workload instance TypeID or sequence number |
| `afakt.worker.id` | string | afakt registered worker TypeID |
| `afakt.secret.id` | string | afakt secret record TypeID (never secret material) |
| `afakt.spiffe.id` | string | Verified SPIFFE URI of a worker, supervisor, or proxy (never raw token or key) |
| `afakt.record.id` | string | Random per-log-record UUID for at-least-once collector deduplication |

### Bounded classification attributes (allowed on metrics, spans, and logs)

Enum values below match the exact kebab-case constants already on `main` where code exists (`agents`, `workloads`, `secrets`) and RFC-0023 for `identity`.

| Attribute | Closed values | Why no OTel convention fits |
| --- | --- | --- |
| `afakt.harness` | `claude`, `codex`, `agy` (`internal/modules/agents/launch.go`) | Coding-agent harness command-line tool managed by afakt |
| `afakt.launch.mode` | `headless`, `acp` | afakt execution driver mode |
| `afakt.launch.outcome` | `succeeded`, `failed`, `cancelled`, `timed-out`, `lost` (`internal/modules/agents/launch.go`) | afakt launch terminal outcomes (synchronous HTTP rejections appear as 4xx on HTTP metrics, and post-admission workload refusals record `failed` with `workload-not-started`) |
| `afakt.launch.reason` | 15 kebab-case values (`activity-not-started`, `workload-not-started`, `workload-not-removed`, `output-too-large`, `output-missing`, `answer-missing`, `harness-failed`, `time-limit`, `exit-unknown`, `repository-refused`, `ref-not-found`, `branch-not-found`, `commit-not-found`, `workspace-full`, `none`) from `agents/internal/domain/launch_outcome.go` and `workloads/workspace.go` | afakt launch failure reasons. Code strips the `-workload-may-still-run` suffix from this label and records it separately on spans and logs as `afakt.workload.may_still_run` |
| `afakt.workload.state` | `waiting`, `provisioning`, `created`, `running`, `exited`, `terminating`, `terminated`, `quarantined`, `lost` (`internal/modules/workloads/workload.go`) | afakt workload lifecycle states |
| `afakt.workload.outcome` | `succeeded`, `failed`, `stopped`, `lost` (`internal/modules/workloads/workload.go`) | afakt workload instance terminal outcomes |
| `afakt.disk.role` | `host`, `system`, `scratch`, `workspace`, `home`, `input`, `output` | Distinguishes host storage from the multi-disk guest layout (system disk separated from configurable container disks) |
| `afakt.hypervisor` | `vz`, `cloud_hypervisor`, `firecracker`, `hcs` | Host virtualization backend (emitted by OS driver) |
| `afakt.worker.pool_hit` | `true`, `false` | Whether an instance claimed a warm VM or cold-booted |
| `afakt.worker.name` | Operator worker names (capped at 32, overflow `other`) | Identifies which worker computer is filling up or failing launches |
| `afakt.llm.profile` | Operator LLM profile names (capped at 16, overflow `other`) | Identifies which subscription or API key account served a model request |
| `afakt.llm.credential_source` | `subscription`, `api_key` | Distinguishes captured native command-line tool subscriptions from provider API keys billed per token |
| `afakt.model.outcome` | `ok`, `provider_error`, `rate_limited`, `refused`, `canceled`, `timeout`, `upstream_unreachable` | Gateway-level outcome distinct from raw HTTP status |
| `afakt.call.operation` | Fixed operation names (`vmimage.resolve`, `vmimage.pull`, etc.) | Already on `main` in `internal/platform/retry/telemetry.go` for outbound retry wrapper |
| `afakt.call.outcome` | `ok`, `recovered`, `failed`, `canceled` | Already on `main` in `internal/platform/retry/telemetry.go` |
| `afakt.egress.decision` | `allow`, `deny` | Proxy egress policy verdict |
| `afakt.egress.deny_reason` | `policy_denied`, `deny_list`, `dns_failed`, `lease_expired`, `quarantined`, `limit_exceeded`, `invalid_authority`, `none` | Proxy refusal categories (`none` when allowed) |
| `afakt.credential.kind` | `llm`, `github_pat`, `github_app`, `http`, `git_signing`, `afakt_api` | Brokered credential kinds from RFC-0009 and RFC-0023 |
| `afakt.identity.kind` | `x509_svid`, `jwt_svid`, `worker_join_token` | SPIFFE credential types from RFC-0023 |
| `afakt.identity.audience` | `worker-api`, `workload-api`, `llm`, `api`, `signing` | SPIFFE token audiences from [RFC-0023](../0023-spiffe-identities/tokens-and-routes.md#audiences) |
| `afakt.secret.type` | `agy-login`, `anthropic-api-key`, `claude-code-oauth-token`, `codex-login`, `gemini-api-key`, `github-app`, `github-packages-token`, `github-token`, `openai-api-key`, `ssh-key` (`internal/modules/secrets/secrettype.go`) | Secret provider types in `internal/modules/secrets` |
| `afakt.secret.operation` | `create`, `resolve`, `refresh`, `rotate`, `check`, `delete` | Secret store and provider lifecycle actions |
| `afakt.workspace.source` | `empty`, `git`, `folder`, `snapshot` | Workspace volume initialization source |
| `afakt.workspace.hydrate_outcome` | `ok`, `repository-refused`, `ref-not-found`, `branch-not-found`, `commit-not-found`, `workspace-full`, `timeout`, `internal` | Guest hydration terminal outcomes (`internal/modules/workloads/workspace.go`) |
| `afakt.model.window` | `short`, `weekly` | Quota window for subscription capacity |
| `afakt.telemetry.signal` | `traces`, `metrics`, `logs` | OTel signal kind on drop counters |
| `afakt.telemetry.reject_reason` | `unknown_field`, `size_limit`, `rate_limit`, `series_limit`, `untrusted_claim` | Reason intake dropped untrusted workload telemetry |

### Span-only and log-only `afakt.*` attributes (unbounded, never metric labels)

| Attribute | Type | Why no OTel convention fits |
| --- | --- | --- |
| `afakt.call.subject` | string | Already on `main` in `internal/platform/retry/telemetry.go` (remote registry or service host) |
| `afakt.call.tries` | int | Already on `main` in `internal/platform/retry/telemetry.go` (attempt count for one retried call) |
| `afakt.workload.may_still_run` | boolean | Records when a `timed-out` or `lost` launch ended without confirmed workload removal |
| `afakt.worker.owner_epoch` | int | Monotonic ownership epoch on worker restart re-adoption |
| `afakt.workload.boot_id` | string | Guest kernel boot ID reported on `hello` to distinguish agent restart from VM reboot |
| `afakt.workload.guest_starts` | int | Count of `afakt-guest` restarts under `s6` in one boot |
| `afakt.model.usage_parsed` | boolean | Whether the gateway parsed provider usage tokens from the response stream |
| `afakt.telemetry.attribute` | string | Name of the capped label attribute that reached its cap |
| `afakt.telemetry.cap` | int | Configured upper limit of distinct values for the capped label |

## Tokens and harness telemetry

### Token counts (open decision for the operator)

The harness stays the vendor's unaltered binary. afakt leaves the harness and its requests untouched, and never scans answers for credentials. Every model request through `llm.afakt.internal` passes through `afakt-workload-proxy` to `POST /v1/llm/requests` on `afakt-server`, where `relay` in `internal/modules/models/internal/app/modelrequest_relay.go` forwards provider response chunks unchanged.

Reading `gen_ai.response.model` and token usage counts from a provider's JSON or Server-Sent Events (SSE) answer raises an explicit question for the operator (**Decision 6** in [Overview](index.md#decisions-to-make)): does read-only extraction of provider usage metadata at the LLM gateway stay within the pass-through rule?

**Recommendation (proposed, planned):** allow read-only metadata extraction, with strict bounds:

1. A planned read-only tee on `relay` inspects only the usage fields in JSON or SSE responses (Anthropic, OpenAI, and Gemini shapes). It forwards every byte unchanged and never stores prompt or reply text or scans responses for credentials.
2. On request completion, `internal/modules/models` records (planned):
   - One durable per-request usage row in the `models` database tables (planned, as the lossless source for spend caps and per-repository totals).
   - `gen_ai.usage.input_tokens`, `gen_ai.usage.output_tokens`, `gen_ai.usage.cache_read.input_tokens`, `gen_ai.usage.cache_write.input_tokens`, and `gen_ai.response.time_to_first_chunk` on the `models.gateway.request` span.
   - `gen_ai.client.inference.usage.{input_tokens,output_tokens,cache_read.input_tokens,cache_write.input_tokens}` counter measurements labeled by `(gen_ai.provider.name, gen_ai.operation.name, gen_ai.token.modality, gen_ai.response.model, afakt.llm.profile)`.
3. If a provider omits usage on an aborted stream or a direct open-egress dial bypasses the door, the planned span records `afakt.model.usage_parsed = false` rather than fabricating zero tokens.

If the operator declines gateway response parsing, token counts wait for provider usage reconciliation APIs (for API keys) or opt-in harness telemetry.

### Harness telemetry (deferred, comes later)

Harness-emitted telemetry (internal agent turns, per-tool timings, and harness-side token reports) isn't on the initial production critical path and comes later. Naming its signals now prevents collisions when it arrives:

- **ACP client instrumentation (preferred first step):** when afakt drives a harness over ACP, afakt's own ACP client in `afakt-server` emits spans following `semantic-conventions-genai v0.1.0`: span names **`invoke_agent {gen_ai.agent.name}`** (registry type `gen_ai.client.invoke_agent`, `gen_ai.operation.name = "invoke_agent"`) per prompt turn and **`execute_tool {gen_ai.tool.name}`** (registry type `gen_ai.execute_tool`, `gen_ai.operation.name = "execute_tool"`) per tool call, linked to the launch's anchor trace, with `gen_ai.agent.name` and token counts from ACP final replies. Prompts, file paths, arguments, and tool outputs stay omitted by default. Because this instruments afakt's own client rather than the vendor binary, it never alters the harness.
- **Harness OTLP intake (open decision):** pointing a harness's own OpenTelemetry environment variables (such as `OTEL_EXPORTER_OTLP_ENDPOINT`) at the worker's intake endpoint may conflict with the rule that afakt doesn't set any variable changing how a harness talks to its provider, telemetry included. This RFC leaves harness OTLP turned off until the operator rules on **Decision 7** in [Overview](index.md#decisions-to-make). If approved later, all harness OTLP records enter through the worker's untrusted intake path ([Design rules](design-rules.md#untrusted-telemetry-from-a-workload)) and strip prompt and tool content unless `telemetry_content: include` is explicitly set on the agent profile.
