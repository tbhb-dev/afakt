---
type: RFC Page
title: Wiring telemetry in the module layout
description: How modules declare telemetry names, production telemetry settings, what cmd/ builds and hands each module, who imports OpenTelemetry, OS drivers and M28 binaries, and test checks under RFC-0018.
x-afakt-id: 01mb7zaq6medss92a2rxn7em75
generated:
  by: antigravity/gemini
  at: "2027-01-01T08:00:00Z"
x-afakt-relations:
  part-of: [index.md]
tags: [observability, opentelemetry, go, layout]
sidebar: {label: Wiring in modules, order: 7}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Wiring telemetry in the module layout

[RFC-0018](../0018-module-layout/index.md) splits Go code into per-area modules under `internal/modules/`, shared runtime packages under `internal/platform/`, and thin program composition roots under `cmd/`. On `main`, `cmd/afakt-server-next/connections.go` and `cmd/afakt-worker-next/connections.go` already call `telemetry.New(ctx, programName, version, lookup)`, yet keep only `providers.Stop` and hand nothing to modules, HTTP servers, or Temporal. Meanwhile, six packages on `main` import `go.opentelemetry.io/otel/...`: `internal/platform/telemetry`, `internal/platform/retry` (with `retrytest`), and the pre-RFC-0018 legacy packages `internal/support/telemetry` and `internal/support/faults` (with `faultstest`).

This page specifies how telemetry and its production settings wire cleanly into RFC-0018 without leaking OpenTelemetry imports into modules or breaking layer checks and RFC-0018 M28 binary allowlists.

![Module telemetry wiring diagram: only internal/platform/telemetry imports OpenTelemetry in the RFC-0018 tree. Platform boundary wrappers for HTTP, retries, Temporal, command-line tools, and the database depend on it. The server builds a runtime from production telemetry settings in connections.go, registers each module's declarations in modules.go, and passes each module a scope and logger. Module declaration packages import only schema types with no SDK. Workflows can't import telemetry and use the Temporal logger only. Under RFC-0018 M28, afakt-workload-proxy links no OpenTelemetry SDK and sends compact telemetry records over the supervisor-proxy pipe to afakt-workload for export. CI compares YAML signal records with each module's declarations.](./wiring.d2)

## Who may import OpenTelemetry

**Proposal (planned): in the RFC-0018 tree, only `internal/platform/telemetry` (and its test helper `internal/platform/telemetry/telemetrytest`) imports `go.opentelemetry.io/otel/...`.**

Under this planned design:

- `internal/platform/telemetry` owns:
  - SDK construction (`Runtime`), OpenTelemetry Protocol (OTLP) exporters for traces, metrics, and logs, `otelslog` bridged beside stderr (`observability-001`, `go-observability-002`), internal drop counters for `afakt.telemetry.dropped`, and unified deadline shutdown (`Stop`).
  - Typed wrapper primitives consumed by the boundary packages:
    - `HTTPMiddleware` -> used by `internal/platform/httpserver`. One middleware checks W3C `traceparent` to start the server span and write `Afakt-Trace-Id`. Before ending the span, it records `http.server.request.duration` and `http.server.active_requests` and emits `http.request.completed`. `internal/platform/problemdetails` (which writes random bytes as `"traceID"` today) migrates to read the active W3C trace ID from context and return `Afakt-Trace-Id`.
    - `TemporalInterceptor` -> used by `internal/platform/temporalworker`. It propagates anchor headers for Span Links and lets short activities start fresh linked root traces (`trace.WithNewRoot()`). It also strips raw external error text and lets long polling activities such as `FollowAgentLaunch` opt out of activity span emission.
    - `CallRecorder` -> used by `internal/platform/retry` (replacing direct OTel imports in `internal/platform/retry/telemetry.go` and migrating `internal/platform/retry/retrytest` to `telemetrytest.Recorder` in the same change per `changes-001`).
    - `CommandWrapper` -> used by `internal/platform/cli`. It starts a root span for the command-line tool and records checked flag types. For long-lived commands, it ends the span on attach, and on exit it flushes within 500 ms.
    - `DBRecorder` -> used by `internal/platform/database` (recording `db.client.operation.duration` and database spans).
  - `Scope`, which modules use for domain spans, slow steps, metrics, and structured log events.
- `internal/platform/telemetry/schema` holds declaration value types (`SpanDef`, `CounterDef`, `HistogramDef`, `UpDownCounterDef`, `GaugeDef`, `LogEventDef`, `AttrDef`, `Enum[T]`, `Catalog`) with **zero** imports of `go.opentelemetry.io/otel/...`, so module declaration packages, docs tools, and M28 binaries link no OTel SDK.
- **`depguard` rule (RFC-0018 M23, planned):** forbids `go.opentelemetry.io/otel` and `go.opentelemetry.io/otel/**` everywhere outside `internal/platform/telemetry/**`. While legacy pre-RFC-0018 packages (`internal/support/telemetry`, `internal/support/faults`, and `internal/support/faults/faultstest`) still exist during the RFC-0018 migration, the `depguard` rule scopes to `newTree` in `test/layers/modules_test.go` (`internal/modules/**`, `internal/platform/**`, `internal/httpapi/**`, `internal/guestclient/**`, `sdk/**`, `cmd/*-next/**`, `cmd/afakt-release/**`, `cmd/afakt-dev/**`, and `cmd/afakt-entrypoint/**`), and expands repo-wide once a follow-up change removes `internal/support/`. That enforces [`observability-014`](../../../../../rules/engineering/observability.yaml#observability-014) without breaking the legacy packages.

## Module declarations (`telemetry/`)

Following RFC-0018's declaration-folder pattern (`actions/`, `alarms/`, `faults/`, `settings/`), every module that emits custom spans, metrics, log events, or attributes adds a public **`telemetry/`** folder:

```text
internal/modules/agents/
  telemetry/
    telemetry.go
```

```go
// internal/modules/agents/telemetry/telemetry.go
package telemetry

import (
	"go.tbhb.dev/afakt/internal/platform/telemetry/schema"
)

var (
	HarnessAttr = schema.EnumAttr("afakt.harness", "claude", "codex", "agy")
	ModeAttr    = schema.EnumAttr("afakt.launch.mode", "headless", "acp")
	OutcomeAttr = schema.EnumAttr("afakt.launch.outcome",
		"succeeded", "failed", "cancelled", "timed-out", "lost")

	LaunchSubmitSpan  = schema.Span("agents.launch.submit", schema.KindInternal, "Q6")
	LaunchCollectSpan = schema.Span("agents.launch.collect", schema.KindInternal, "Q3")

	LaunchStartDuration = schema.Histogram(
		"afakt.agent.launch.start_duration", "s", schema.MediumBuckets, "Q3",
		HarnessAttr, ModeAttr,
	)

	LaunchEndedEvent = schema.LogEvent(
		"agents.launch.ended", "agent launch ended", []schema.Level{schema.LevelInfo, schema.LevelError}, "Q1", "Q2",
	)
)

func All() schema.Catalog {
	return schema.NewCatalog("agents",
		schema.WithSpans(LaunchSubmitSpan, LaunchCollectSpan),
		schema.WithMetrics(LaunchStartDuration),
		schema.WithLogEvents(LaunchEndedEvent),
		schema.WithAttributes(HarnessAttr, ModeAttr, OutcomeAttr),
	)
}
```

- **Imports (RFC-0018 M15, planned):** `telemetry/` imports only its module's root and `internal/platform/telemetry/schema`.
- **Exported `All()` (RFC-0018 M10, planned):** `test/layers/modules_test.go` adds `telemetry` to `declared` (`^(actions|alarms|faults|settings|telemetry)$`). The layer test then checks `All()` automatically.
- **Forbidden in `workflows/` (planned):** `test/layers/modules_test.go` forbids `internal/workflows` from importing `telemetry/` or `internal/platform/telemetry` (as M16 forbids `settings/`), preventing non-deterministic spans or metrics during Temporal replay.
- **No free-form metric labels (planned):** `schema.Histogram` and `schema.Counter` accept only `schema.LabelAttr` values (closed enums or explicitly capped sets). Passing an ID attribute or plain `string` doesn't compile.

## Production telemetry settings

OpenTelemetry's critical-path ruling includes production settings so servers, workers, and supervisors run with uniform, explicit defaults rather than ad-hoc environment variables. None of these `[telemetry]` keys exists on `main` yet (planned).

### Server and worker `[telemetry]` configuration

Under this planned design, `afakt-server` and `afakt-worker` read a `[telemetry]` table in their configuration file (overridden by flags and standard OpenTelemetry environment variables). Telemetry is product data in every mode ([Overview](index.md#whats-settled)), so neither server nor worker has an `off` mode:

| Key | Type | Embedded default | Hosted (production) default | Meaning |
| --- | --- | --- | --- | --- |
| `telemetry.mode` | `embedded` \| `hosted` | `embedded` | `hosted` | Selects the in-process collector (`embedded`) or external OTLP export (`hosted`) |
| `telemetry.endpoint` | URL | Server collector path (or loopback `http://127.0.0.1:4318`) | Required in `hosted` (for example, external Grafana Alloy or Loki, Grafana, Tempo, and Mimir (LGTM) OTLP endpoint) | OTLP HTTP/gRPC destination. Overridden by `OTEL_EXPORTER_OTLP_ENDPOINT` (`observability-004`) |
| `telemetry.environment` | string | `dev` | Required (for example, `prod`) | Sets `deployment.environment.name` on all resources (`observability-006`) |
| `telemetry.log_level` | `debug` \| `info` \| `warn` \| `error` | `info` | `info` | Lowest log level for both OTLP export and stderr (`observability-012`) |
| `telemetry.log_format` | `json` \| `text` | `text` | `json` | Stderr formatting (OTLP logs always use structured records) |
| `telemetry.export_timeout` | duration | `10s` | `10s` | Per-batch OTLP export deadline |
| `telemetry.shutdown_timeout` | duration | `2s` (`500ms` command-line tool) | `2s` (`500ms` command-line tool) | Unified shutdown flush deadline with retries off (`go-observability-009`) |
| `telemetry.max_queue_size` | int | `4096` | `8192` | Bounded in-memory queue per signal. Drops newest on overflow and increments `afakt.telemetry.dropped` (`observability-005`) |
| `telemetry.self_observability` | boolean | `false` | `true` | Enables Go OTel SDK self-metrics (`otel.sdk.*`) via `OTEL_GO_X_OBSERVABILITY=true` |
| `telemetry.caps.profiles` / `models` / `workers` | int | `16` / `16` / `32` | `16` / `16` / `32` | Hard cardinality caps before overflow to `"other"` |

### Reconciling `observability-003` with local runs

Approved rule [`observability-003`](../../../../../rules/engineering/observability.yaml#observability-003) and draft security control [`Telemetry off by default (C13)`](../../engineering/security/controls/telemetry-off-by-default.md) disagree about what a program without a configured collector path does when `OTEL_EXPORTER_OTLP_ENDPOINT` is empty (**Decision 13** in [Overview](index.md#decisions-to-make)):

- Approved rule [`observability-003`](../../../../../rules/engineering/observability.yaml#observability-003) says a program without a documented collector path uses the loopback address (port `4318` for HTTP, port `4317` for gRPC).
- Draft security control [`Telemetry off by default (C13)`](../../engineering/security/controls/telemetry-off-by-default.md) says `afakt` starts telemetry only when `OTEL_EXPORTER_OTLP_ENDPOINT` has an `http` or `https` URL, with no default address. On `main` today, `internal/platform/telemetry/telemetry.go` follows `C13` and returns `nil, nil` when `OTEL_EXPORTER_OTLP_ENDPOINT` is empty.

**Recommendation (proposed, Decision 13):** follow approved rule `observability-003` for runtime binaries and update draft control [`Telemetry off by default (C13)`](../../engineering/security/controls/telemetry-off-by-default.md) to drop its off-without-address requirement (keeping its field allowlist and no-error-text requirements):

1. **Services with a documented path (planned):** `afakt-server`, `afakt-worker`, `afakt-workload`, and server-connected `afakt` commands send over that path by default, overridden by `OTEL_EXPORTER_OTLP_ENDPOINT` (`observability-004`).
2. **Standalone programs with no configured path (planned):** these default to loopback `http://127.0.0.1:4318` (`observability-003`). Because export runs asynchronously with silent non-blocking failure (`observability-005`), an absent local collector doesn't slow or fail the program. If the operator instead chooses to keep `C13` for standalone local commands, `observability-003` narrows to services only.
3. **Unit tests:** modules continue to get `telemetry.NoopScope()` whenever a test passes `Deps{Telemetry: nil}` (`go-observability-004`).

### Collector destination per process

Planned destination routing for each binary under this design:

| Process | Planned destination source |
| --- | --- |
| `afakt-server` | Reads `[telemetry]` config (`embedded` -> in-process collector, `hosted` -> `telemetry.endpoint` or `OTEL_EXPORTER_OTLP_ENDPOINT`) |
| `afakt-worker` | Defaults to the server's authenticated `worker/v1` telemetry route over its existing mTLS connection, or a worker-configured `telemetry.endpoint` / `OTEL_EXPORTER_OTLP_ENDPOINT` (for example, host Grafana Alloy) |
| `afakt-workload` | Supervisors don't inherit the worker's environment ([Keeping the trace together](../../engineering/architecture/observability/instrumentation.md#keeping-the-trace-together)). `afakt-worker` writes the supervisor's telemetry destination (the server's `workload/v1` telemetry route address and environment name, or the configured local collector address if set) into the supervisor start record beside the launch anchor `traceparent` |
| `afakt-workload-proxy` | Doesn't need a collector address or socket. Sends compact structured telemetry records over the existing supervisor-proxy pipe to `afakt-workload`, which exports them through its runtime (see [Guest and sandboxed binaries](#guest-and-sandboxed-binaries-m28)) |
| `afakt` / `af` | Uses the connected server's telemetry route (falling back to a bounded local file when offline, or loopback `127.0.0.1:4318` for `--local` runs under Decision 13 unless the operator sets `OTEL_EXPORTER_OTLP_ENDPOINT`) |

## Program wiring and module dependencies

This section describes planned wiring for `cmd/` and `internal/modules/` once the updated `internal/platform/telemetry` package merges.

### In `cmd/<program>/connections.go`

`connect()` builds `*telemetry.Runtime` once from `[telemetry]` configuration and environment (`lookup`). In `connections.close()`, `c.telemetry.Stop(cfg.Telemetry.ShutdownTimeout)` runs **after** HTTP servers, Temporal workers, and background runners drain, flushing logs, traces, and metrics under one deadline with retries off (`go-observability-009`).

```go
// cmd/afakt-server/connections.go
rt, err := telemetry.New(ctx, telemetry.Config{
	Service:     programName,
	Version:     version,
	Mode:        cfg.Telemetry.Mode,
	Environment: cfg.Telemetry.Environment,
	InstanceID:  cfg.InstanceID, // omitted in afakt-workload and CLI runs
	Endpoint:    cfg.Telemetry.Endpoint,
	LookupEnv:   lookup,
})
```

### In `cmd/<program>/modules.go`

As `cmd/` hands each module a scoped database handle (`c.db.For("agents")`), `cmd/` registers each module's `All()` catalog on `c.telemetry` and passes the resulting `*telemetry.Scope` and `*slog.Logger` in `Deps`:

```go
// cmd/afakt-server/modules.go
agentsTel, err := c.telemetry.For(agentstelemetry.All())
if err != nil {
	return fmt.Errorf("register agents telemetry: %w", err)
}

agentsMod, err := agentsserver.New(agentsserver.Deps{
	DB:        c.db.For("agents"),
	Temporal:  c.workflows.temporal.Client,
	Log:       c.telemetry.Logger("agents"),
	Telemetry: agentsTel,
	// ...
})
```

What `c.telemetry.For(catalog)` guarantees at startup:

1. **Global name uniqueness.** If two modules declare the same metric, span, log event, or custom attribute name, `For` returns an error before listeners open.
2. **Pre-created metric instruments (`go-observability-008`).** `For` creates every counter, up-down counter, histogram, and gauge in `catalog` once at startup, never on a hot request path.
3. **Nil-safe fallback (`go-observability-004`).** If a unit test constructs a module with `Deps{Telemetry: nil}`, `New` substitutes `telemetry.NoopScope()`.
4. **No global providers.** Only `cmd/` builds `*telemetry.Runtime`. Modules never call `otel.GetTracerProvider()` or `slog.Default()`.

### Inside a module (`app`, `adapters`, `store`, `activities`)

Ordinary code logs through its injected `*slog.Logger` with `ctx`. When recording a declared span, slow step, metric, or log event, code uses its injected `*telemetry.Scope` and declared handles:

```go
// internal/modules/agents/internal/app/launch_run.go
ctx, end := r.tel.Start(ctx, agentstelemetry.LaunchCollectSpan,
	telemetry.NewRoot(),
	telemetry.Link(anchorTraceparent),
	telemetry.LinkIfPresent(teardownTraceparent),
	telemetry.Attr(sharedtelemetry.AgentLaunchID, record.Launch.LaunchID),
)
defer func() { end(err) }()

r.tel.Event(ctx, agentstelemetry.LaunchEndedEvent,
	sharedtelemetry.AgentLaunchID.Value(record.Launch.LaunchID),
	agentstelemetry.OutcomeAttr.Value(result.Outcome),
)
```

`end(err)` inspects `faults.Of(err)`, sets `error.type` and span status when `err != nil` (`observability-013`), and then calls `span.End()`. Code can never forget `SetStatus` or leak raw `err.Error()` onto a span.

## OS drivers and M28 binaries

### OS-specific telemetry (`osdrivers`)

Planned telemetry code tied to one operating system or hypervisor sits inside its `osdrivers` package:

- Host disk and memory collectors sit in `internal/platform/osdrivers/diskspace` and `internal/platform/osdrivers/memory`. Both folders already exist on `main`, where `diskspace.Free` returns free bytes only and `memory.Total` returns total bytes only. Planned extensions add used and available host byte readings.
- Hypervisor boot, pause, snapshot, and stop spans (`workloads.vm.boot`, `workloads.vm.stop`) sit in `internal/modules/workloads/internal/osdrivers/{linux,macos,windows}/` (folders already present on `main`).

Each driver accepts `*telemetry.Scope` (or a narrow callback interface) and emits declared handles from `workloads/telemetry` without importing OpenTelemetry (planned).

### Guest and sandboxed binaries (M28)

Under [RFC-0018 rule M28](../0018-module-layout/rules.md#programs), **four** binaries have strict `linked_test` allowlists: `afakt-guest`, `afakt-guest-init`, `afakt-entrypoint`, **and `afakt-workload-proxy`** (`cmd/afakt-workload-proxy-next/BUILD.bazel` contains no OpenTelemetry packages). Also, [RFC-0019](../0019-workload-trust-boundary/processes.md#the-socket-of-the-proxy-server-connection) sandboxes `afakt-workload-proxy` so it can't open files, resolve DNS for the server on Linux, or dial host loopback on macOS. It opens outgoing TCP and UDP connections to external sites itself (flows 15 and 16 in RFC-0019 `workload.d2`), while all host-local and server communication goes through the supervisor-proxy pipe (flows 9 and 10) and supervisor-passed sockets (the guest connection, the proxy-server connection, and control-socket calls).

**Proposal (Decision 9 in [Overview](index.md#decisions-to-make), planned):** keep **all four M28 binaries** free of the OpenTelemetry SDK:

1. **Guest binaries (`afakt-guest`, `afakt-guest-init`, `afakt-entrypoint`):** `afakt-guest` parses `trace_id` from incoming W3C `traceparent` HTTP headers on `api/guest/v1` (`internal/httpapi/guest`) with a small stdlib-only parser and writes `trace_id` onto its structured JSON logs. When a container ends, the guest posts nothing. Instead, `afakt-workload-proxy` calls `GET /v1/containers/{name}/exit` and waits for the response. The proxy already has the launch anchor and correlates `workloads.container.exited` directly.
2. **Workload proxy (`afakt-workload-proxy`):** `afakt-workload-proxy` imports only zero-SDK declaration types (`internal/platform/telemetry/schema`). It sends compact, bounded telemetry records (span name, timestamps, parent `traceparent` or anchor link, status, closed-set attributes, and counter deltas) over the existing **supervisor-proxy pipe** (flow 10, which already transports events and logs in RFC-0019 `workload.d2`). `afakt-workload` (not under M28) translates those records into OTLP spans, metrics, and log events (tagged with instrumentation scope `afakt-workload-proxy`) and exports them over the supervisor's collector route. Because `afakt-workload` enforces size and rate caps on pipe records, a compromised proxy can't flood the collector or spoof another workload's IDs.

**Alternative considered (Option B):** widen `cmd/afakt-workload-proxy-next/BUILD.bazel`'s M28 `linked_test` to link `internal/platform/telemetry` and have `afakt-workload` pass a pre-opened socket to a `workload/v1` telemetry route with a dedicated SPIFFE audience (`telemetry`). This RFC recommends Option A (pipe forwarding through `afakt-workload`) because it doesn't add third-party packages to the proxy's attack surface and doesn't need a new sandboxed socket or SPIFFE token audience.

## How tests check it

Planned checks to enforce this wiring across code and docs (beyond the existing M28 `linked_test` targets on `main`):

| Check | Tool or package | What it proves |
| --- | --- | --- |
| Unit and module telemetry assertions | `internal/platform/telemetry/telemetrytest` | Provides an in-memory `Recorder` (`tracetest.SpanRecorder`, `metric.ManualReader`, log record capture) and `Recorder.Scope(catalog)` so module tests assert exact spans, Span Links, `len(span.Events) == 0`, metric data points, and log events without a collector |
| Single OTel importer (`observability-014`) | `depguard` in `.golangci.yml` | Refuses `go.opentelemetry.io/otel/...` outside `internal/platform/telemetry/...` in the RFC-0018 tree (and repo-wide once `internal/support/` retires) |
| Logger discipline (`go-observability-001`, `observability-011`) | `sloglint` + custom analyzer | Refuses `slog.Default()`, non-`Context` log calls, non-constant log messages, and log-and-return error paths |
| Module layer rules | `//test/layers` (`modules_test.go`) | Verifies `telemetry/` exports `All()`, imports only root + `telemetry/schema`, and isn't imported by `workflows/` |
| M28 binary boundary | `linked_test` on all four M28 binaries | Proves `afakt-guest`, `afakt-guest-init`, `afakt-entrypoint`, and `afakt-workload-proxy` never link OpenTelemetry SDK packages |
| Docs-to-code parity | `//docs:telemetry_test` | Compares every module's `All()` catalog against CUE-validated YAML records in `docs/src/telemetry/`, failing on any unlisted Go name or stale `built` YAML record |
| Secret-leak guard (`observability-010`) | Canary tests per API route and command-line tool command | Runs each handler and command with a known canary secret and fails if the canary appears in any recorded span, log, or metric |
| Collector failure safety (`observability-005`, `go-observability-009`) | `internal/platform/telemetry` tests | Verifies identical exit status and bounded shutdown when collector is absent, refusing, or stalled |

## Rule updates

Existing rules need small wording updates when the new `internal/platform/telemetry` package merges. The same change removes the old wording (`changes-001`).

1. [`observability-014`](../../../../../rules/engineering/observability.yaml#observability-014): clarify that `internal/platform/telemetry` is the only importer of OpenTelemetry packages and that each module emits its spans and metrics through declared `telemetry/` handles on `*telemetry.Scope`.
2. [`go-observability-004`](../../../../../rules/engineering/go/observability.yaml#go-observability-004): update constructor parameters from raw `TracerProvider` and `MeterProvider` to `*telemetry.Scope` (with `nil` falling back to `telemetry.NoopScope()`), because modules no longer import OpenTelemetry provider interfaces directly.
