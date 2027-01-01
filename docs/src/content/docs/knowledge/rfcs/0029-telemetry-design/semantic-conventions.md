---
type: RFC Page
title: OpenTelemetry semantic conventions and custom attributes
description: Standard OpenTelemetry attributes and metrics pinned to semantic conventions v1.45.0 and semantic-conventions-genai, custom afakt.* attributes with reasons, token counting, and deferred harness telemetry.
x-afakt-id: 01mb7zaq6ffess6fn0amdb5a52
generated:
  by: antigravity/gemini
  at: "2027-01-01T06:35:00Z"
x-afakt-relations:
  part-of: [index.md]
tags: [observability, opentelemetry]
sidebar: {label: Semantic conventions, order: 2}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# OpenTelemetry semantic conventions and custom attributes

Rule [`observability-007`](../../../../../rules/engineering/observability.yaml#observability-007) requires afakt to take names from the OpenTelemetry semantic conventions first and add a dotted `afakt.*` name only when no standard convention fits.

## Pinned sources read

Every standard name and stability status below matches the pinned sources in this repository and upstream OpenTelemetry repositories:

- **Core semantic conventions:** `go.mod` pins `go.opentelemetry.io/otel v1.48.0`, whose newest bundled semantic convention package is `go.opentelemetry.io/otel/semconv/v1.45.0` (`SchemaURL = "https://opentelemetry.io/schemas/1.45.0"`), inspected directly in `vendor/go.opentelemetry.io/otel/semconv/v1.45.0/attribute_group.go`, `vendor/go.opentelemetry.io/otel/semconv/v1.45.0/MIGRATION.md`, and `vendor/go.opentelemetry.io/otel/semconv/v1.45.0/otelconv/metric.go`. HTTP metric helpers come from `vendor/go.opentelemetry.io/otel/semconv/v1.43.0/httpconv/metric.go`.
- **GenAI semantic conventions:** generative AI conventions moved out of the core repository into `open-telemetry/semantic-conventions-genai` and aren't present in `vendor/go.opentelemetry.io/otel/semconv/v1.45.0/attribute_group.go`. Names and statuses below follow `open-telemetry/semantic-conventions-genai` (all in `Development`).

## Standard attributes (`semconv/v1.45.0`)

| Attribute | Stability (`v1.45.0`) | Where used | afakt usage |
| --- | --- | --- | --- |
| `service.name` | Stable | Resource (all signals) | Fixed program name (`afakt-server`, `afakt-worker`, `afakt-workload`, `afakt-workload-proxy`, `afakt-watchdog`, `afakt`, `af`) |
| `service.version` | Stable | Resource (all signals) | Release version or `dev` |
| `service.instance.id` | Development | Resource (long-lived services only) | Server or worker instance ID, omitted on ephemeral supervisors, proxies, and command-line tool runs |
| `deployment.environment.name` | Development | Resource (all signals, required on logs) | Environment name (such as `prod` or `dev`) |
| `os.type` | Development | Resource | `linux`, `darwin`, or `windows` |
| `host.arch` | Development | Resource | `amd64` or `arm64` |
| `http.request.method` | Stable | HTTP spans, HTTP metrics | Standard HTTP method (`GET`, `POST`, `DELETE`) |
| `http.route` | Stable | HTTP server spans and metrics | Matched `http.ServeMux` route pattern (never raw request path) |
| `http.response.status_code` | Stable | HTTP spans and metrics | Numeric HTTP status code |
| `server.address` | Stable | HTTP and RPC client spans | Destination host or service name (never credentials) |
| `server.port` | Stable | HTTP and RPC client spans | Destination port |
| `url.scheme` | Stable | HTTP spans | `http` or `https` |
| `network.protocol.version` | Stable | HTTP spans | `1.1` or `2` |
| `error.type` | Stable | Spans, logs, metrics | Fault slug (from `internal/modules/faults`) or bounded error code, or `"failure"` when unnamed, never raw error text |
| `rpc.system.name` | Development | Guest control API spans and metrics | `"jsonrpc"` for the guest control stream |
| `rpc.method` | Development | Guest control API spans and metrics | Fixed method name (`workspace.hydrate`, `container.create`, `container.start`, `exec`, `syncClock`) |
| `rpc.status_code` | Development | Guest control API spans and metrics | Bounded JSON-RPC error code (renamed from `rpc.response.status_code` in `v1.45.0`) |
| `jsonrpc.protocol.version` | Development | Guest control API spans | `"2.0"` |
| `jsonrpc.request.id` | Development | Guest control API spans and logs only | Request correlation ID (never a metric label) |
| `db.system.name` | Stable | Database spans and metrics | `"sqlite"` or `"postgresql"` |
| `db.operation.name` | Stable | Database spans and metrics | Bounded SQL verb (`SELECT`, `INSERT`, `UPDATE`, `DELETE`, `TX`) |
| `db.collection.name` | Stable | Database spans and metrics | Table name from the module's migrations |
| `container.name` | Development | Workload container spans and logs | Spec container name (`main`, init, or sidecar name) |
| `container.id` | Stable | Workload container spans and logs only | `containerd` container ID (never a metric label) |
| `container.image.name` | Stable | Image pull and container spans only | Image repository without digest or credentials |
| `container.runtime.name` | Development | Container lifecycle spans | `"containerd"` |
| `process.exit.code` | `Release_Candidate` | Container exit and command-line tool spans and logs | Numeric exit status |
| `process.args_count` | Development | Command and exec spans | Argument count (never raw `argv`) |
| `vcs.provider.name` | Development | Workspace and forge spans and metrics | Bounded forge kind (`github`) |
| `vcs.repository.name` | `Release_Candidate` | Workspace and launch spans and logs only | Repository identifier, **never** a metric label |
| `vcs.ref.head.name` | Development | Workspace spans and logs only | Checked-out branch or ref name, **never** a metric label |
| `vcs.ref.head.revision` | Development | Workspace spans and logs only | Full commit SHA, **never** a metric label |
| `tls.protocol.version` | Development | Link and proxy connection logs and spans | Negotiated Transport Layer Security (TLS) version (`1.3`) |
| `tls.curve` | Development | Link and proxy connection logs and spans | Negotiated key-exchange group (such as `X25519MLKEM768` or `X25519`) |
| `dns.question.name` | Development | Proxy DNS spans and logs only | Queried domain name, **never** a metric label |
| `system.filesystem.mountpoint` | `Release_Candidate` | Host disk gauges | Bounded disk role path or mount class |
| `system.filesystem.state` | `Release_Candidate` | Host disk gauges | `used` or `free` |
| `system.memory.state` | Development | Host memory gauges | `used` or `free` |
| `otel.event.name` | Development | Log events (also OpenTelemetry Protocol (OTLP) `EventName`) | Fixed dotted event name |

Note on `v1.45.0` migrations verified in `vendor/go.opentelemetry.io/otel/semconv/v1.45.0/MIGRATION.md`:

- `rpc.response.status_code` became `rpc.status_code`. afakt uses `rpc.status_code`.
- `messaging.system` became `messaging.system.name`. Any spans for the NATS event bus use `messaging.system.name = "nats"`.

## Standard metrics (`semconv/v1.45.0` and `otelconv`)

| Metric | Instrument | Unit | Stability | Usage in afakt |
| --- | --- | --- | --- | --- |
| `http.server.request.duration` | Float64Histogram (`ShortBuckets`) | `s` | Stable | Every HTTP server route (`REST`, `worker-api`, `workload-api`, `admin`) |
| `http.server.active_requests` | Int64UpDownCounter | `{request}` | Development | Active requests per server listener and route |
| `http.client.request.duration` | Float64Histogram (`ShortBuckets`) | `s` | Stable | Outbound HTTP client calls (GitHub API, worker-to-server, supervisor-to-server) |
| `rpc.client.call.duration` | Float64Histogram (`ShortBuckets`) | `s` | Development | Proxy-to-guest JSON-RPC calls |
| `db.client.operation.duration` | Float64Histogram (`ShortBuckets`) | `s` | Stable | SQLite and PostgreSQL operations in `internal/platform/database` |
| `otel.sdk.exporter.*.exported` | Int64Counter | `{span}` / `{log_record}` / `{data_point}` | Development | Built-in SDK export health from `semconv/v1.45.0/otelconv` |
| `otel.sdk.processor.*.queue.size` | Int64UpDownCounter | `{span}` / `{log_record}` | Development | Built-in SDK queue saturation from `semconv/v1.45.0/otelconv` |

## GenAI semantic conventions (`semantic-conventions-genai`)

Because `gen_ai.*` attributes and metrics live in `open-telemetry/semantic-conventions-genai` rather than `semconv/v1.45.0`, `internal/platform/telemetry` declares typed constants matching those exact names until a Go semantic-conventions package exports them. GenAI conventions have `Development` status. If upstream renames one before stability, afakt updates the name everywhere in one change (`changes-001`).

| Name | Kind | Status | Values and afakt usage |
| --- | --- | --- | --- |
| `gen_ai.operation.name` | Attribute (span, metric) | Development | `chat` (Anthropic, OpenAI), `generate_content` (Gemini), and later `invoke_agent`, `execute_tool` for Agent Client Protocol (ACP) or harness spans |
| `gen_ai.provider.name` | Attribute (span, metric) | Development | Canonical vendor name: `anthropic` (`claude-code`, `anthropic-api`), `openai` (`codex`, `openai-api`), `gcp.gemini` (`agy`, `gemini-api`) |
| `gen_ai.request.model` | Attribute (span, log) | Development | Model requested by the harness (parsed from request head or JSON without logging prompt text) |
| `gen_ai.response.model` | Attribute (span, log, capped metric label) | Development | Actual model returned by the provider (capped at 64 distinct values on metrics, with overflow mapped to `other`) |
| `gen_ai.usage.input_tokens` | Attribute (span, log) | Development | Total input tokens reported by the provider (per the GenAI convention, includes cached input tokens) |
| `gen_ai.usage.output_tokens` | Attribute (span, log) | Development | Output tokens reported by the provider |
| `gen_ai.usage.cache_read.input_tokens` | Attribute (span, log) | Development | Input tokens served from provider prompt cache |
| `gen_ai.usage.cache_creation.input_tokens` | Attribute (span, log) | Development | Input tokens written to provider prompt cache (Anthropic) |
| `gen_ai.token.type` | Attribute (metric) | Development | Closed set: `input`, `output`, `cache_read`, `cache_creation` |
| `gen_ai.client.token.usage` | Int64Histogram (`{token}`) | Development | Per-request token distribution (and total through `_sum`) by `gen_ai.provider.name`, `gen_ai.response.model`, `gen_ai.token.type`, and `afakt.llm.profile` |
| `gen_ai.client.operation.duration` | Float64Histogram (`MediumBuckets`, `s`) | Development | Total duration of an upstream model call in the `models` gateway |
| `gen_ai.agent.name` | Attribute (span, log, later) | Development | Agent profile name on deferred ACP or harness spans |

## Custom `afakt.*` attributes

Every `afakt.*` attribute below fills a concept that no OpenTelemetry semantic convention defines. These identifiers use the uniform dotted form `afakt.<noun>.id` (settling earlier inconsistency between `afakt.secret.id`, `afakt.secret_id`, and `launch_id`). On `main`, `internal/modules/agents/internal/app/launch_run.go` logs `"launch_id"`. That moves to `afakt.agent_launch.id` with no alias.

### Correlation identifiers (spans and logs only)

Never put these on metric labels or resource attributes.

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

| Attribute | Closed values | Why no OTel convention fits |
| --- | --- | --- |
| `afakt.harness` | `claude`, `codex`, `agy` | Coding-agent harness command-line tool managed by afakt |
| `afakt.launch.mode` | `headless`, `acp` | afakt execution driver mode |
| `afakt.launch.outcome` | `succeeded`, `failed`, `cancelled`, `timed_out`, `lost`, `refused` | afakt launch state machine terminal outcomes |
| `afakt.launch.reason` | Fixed enum (`harness_failed`, `time_limit`, `output_too_large`, `workload_not_started`, `repository_unavailable`, `repository_not_copied`, `workload_not_removed`, `exit_unknown`, `twin`, `no_worker`, `account_limit`, `none`) | afakt domain launch failure reasons |
| `afakt.workload.state` | Fixed enum (`queued`, `reserved`, `starting`, `running`, `stopping`, `suspended`, `ended`, `lost`, `quarantined`) | afakt workload lifecycle states |
| `afakt.workload.outcome` | `succeeded`, `failed`, `stopped`, `timed_out`, `lost`, `quarantined` | afakt workload instance terminal outcomes |
| `afakt.workload.disk.role` | `system`, `scratch`, `workspace`, `home`, `input`, `output` | Multi-disk guest layout (system disk separated from configurable container disks) |
| `afakt.hypervisor` | `vz`, `cloud_hypervisor`, `firecracker`, `hcs` | Host virtualization backend (emitted by OS driver) |
| `afakt.worker.pool_hit` | `true`, `false` | Whether an instance claimed a warm VM or cold-booted |
| `afakt.worker.name` | Operator worker names (capped at 32, overflow `other`) | Identifies which worker computer is filling up or failing launches |
| `afakt.llm.profile` | Operator LLM profile names (capped at 32, overflow `other`) | Identifies which subscription or API key account served a model request |
| `afakt.llm.credential_source` | `subscription`, `api_key` | Distinguishes captured native command-line tool subscriptions from provider API keys billed per token |
| `afakt.model.outcome` | `ok`, `provider_error`, `rate_limited`, `refused`, `canceled`, `timeout`, `upstream_unreachable` | Gateway-level outcome distinct from raw HTTP status |
| `afakt.call.operation` | Fixed operation names (`vmimage.resolve`, `vmimage.pull`, etc.) | Already on `main` in `internal/platform/retry/telemetry.go` for outbound retry wrapper |
| `afakt.call.outcome` | `ok`, `recovered`, `failed`, `canceled` | Already on `main` in `internal/platform/retry/telemetry.go` |
| `afakt.egress.decision` | `allow`, `deny` | Proxy egress policy verdict |
| `afakt.egress.deny_reason` | Fixed enum (`policy_denied`, `deny_list`, `dns_failed`, `lease_expired`, `quarantined`, `limit_exceeded`, `invalid_authority`) | Proxy refusal categories |
| `afakt.credential.kind` | `llm`, `github_pat`, `github_app`, `http`, `git_signing`, `afakt_api` | Brokered credential kinds from RFC-0009 and RFC-0023 |
| `afakt.identity.kind` | `x509_svid`, `jwt_svid`, `worker_join_token` | SPIFFE credential types from RFC-0023 |
| `afakt.identity.audience` | `worker_api`, `workload_api`, `llm`, `api`, `signing` | SPIFFE token audiences from RFC-0023 |
| `afakt.secret.type` | `claude_oauth`, `codex_login`, `agy_login`, `anthropic_api_key`, `openai_api_key`, `gemini_api_key`, `github_app`, `github_pat`, `ssh_key`, `http` | Secret provider types in `internal/modules/secrets` |
| `afakt.secret.operation` | `create`, `resolve`, `refresh`, `rotate`, `check`, `delete` | Secret store and provider lifecycle actions |
| `afakt.workspace.source` | `empty`, `git`, `folder`, `snapshot` | Workspace volume initialization source |
| `afakt.workspace.hydrate_outcome` | `ok`, `repository_refused`, `ref_not_found`, `branch_not_found`, `commit_not_found`, `workspace_full`, `timeout`, `internal` | Guest hydration terminal outcomes |
| `afakt.model.window` | `short`, `weekly` | Quota window for subscription capacity |
| `afakt.telemetry.signal` | `traces`, `metrics`, `logs` | OTel signal kind on drop counters |
| `afakt.telemetry.reject_reason` | `unknown_field`, `size_limit`, `rate_limit`, `series_limit`, `untrusted_claim` | Reason intake dropped untrusted workload telemetry |

### Span-only and log-only `afakt.*` attributes (unbounded, never metric labels)

| Attribute | Type | Why no OTel convention fits |
| --- | --- | --- |
| `afakt.call.subject` | string | Already on `main` in `internal/platform/retry/telemetry.go` (remote registry or service host) |
| `afakt.call.tries` | int | Already on `main` in `internal/platform/retry/telemetry.go` (attempt count for one retried call) |
| `afakt.worker.owner_epoch` | int | Monotonic ownership epoch on worker restart re-adoption |
| `afakt.workload.boot_id` | string | Guest kernel boot ID reported on `hello` to distinguish agent restart from VM reboot |
| `afakt.workload.guest_starts` | int | Count of `afakt-guest` restarts under `s6` in one boot |
| `afakt.model.ttft_ms` | float64 | Time to first response byte or Server-Sent Events (SSE) chunk at the gateway (also histogram `afakt.model.ttft.duration`) |
| `afakt.model.usage_parsed` | boolean | Whether the gateway parsed provider usage tokens from the response stream |
| `afakt.telemetry.attribute` | string | Name of the capped label attribute that reached its cap |
| `afakt.telemetry.cap` | int | Configured upper limit of distinct values for the capped label |

## Tokens and harness telemetry

### Token counts (follows the model route)

The harness stays the vendor's unaltered binary, and afakt never alters how a harness talks to its provider or decrypts non-door TLS. Token counts come from **`internal/modules/models` (the LLM gateway on `afakt-server`)**:

1. Every model request through `llm.afakt.internal` passes through `afakt-workload-proxy` to `POST /v1/llm/requests` on `afakt-server`.
2. In `internal/modules/models/internal/app/modelrequest_relay.go`, `relay` already copies provider response chunks unchanged to the proxy. A read-only tee inspects the response stream (JSON or SSE for Anthropic, OpenAI, and Gemini formats) to extract `gen_ai.response.model` and usage counters (`input_tokens`, `output_tokens`, `cache_read`, `cache_creation`) without altering any forwarded byte.
3. On request completion, the gateway records:
   - The durable per-request usage row in the `models` database tables (lossless source for spend caps and per-repository totals).
   - `gen_ai.usage.*` attributes on the `models.gateway.request` span.
   - `gen_ai.client.token.usage` histogram measurements labeled by `(gen_ai.provider.name, gen_ai.response.model, gen_ai.token.type, afakt.llm.profile)`.
4. If a provider omits usage on an aborted stream or a direct open-egress dial bypasses the door, the span records `afakt.model.usage_parsed = false` rather than fabricating zero tokens.

### Harness telemetry (deferred, comes later)

Harness-emitted telemetry (internal agent turns, per-tool timings, and harness-side token reports) isn't on the initial production critical path and comes later. Naming its signals now prevents collisions when it arrives:

- **ACP client instrumentation (preferred first step):** when afakt drives a harness over ACP, afakt's own ACP client in `afakt-server` emits `gen_ai.invoke_agent` spans per prompt turn and `gen_ai.execute_tool` child spans per tool call, linked to the launch's anchor trace, with `gen_ai.agent.name` and `gen_ai.client.token.usage` from ACP final replies. Prompts, file paths, arguments, and tool outputs stay omitted by default. Because this instruments afakt's own client rather than the vendor binary, it never alters the harness.
- **Harness OTLP intake (open decision):** pointing a harness's own OpenTelemetry environment variables (such as `OTEL_EXPORTER_OTLP_ENDPOINT`) at the worker's intake endpoint may conflict with the rule that afakt doesn't set any variable changing how a harness talks to its provider, telemetry included. This RFC leaves harness OTLP turned off until the operator rules on Decision 6 in [Overview](index.md#decisions-to-make). If approved later, all harness OTLP records enter through the worker's untrusted intake path ([Design rules](design-rules.md#untrusted-telemetry-from-a-workload)) and strip prompt and tool content unless `telemetry_content: include` is explicitly set on the agent profile.
