---
type: RFC Page
title: Wiring telemetry in the module layout
description: How modules declare telemetry names, what cmd/ builds and hands each module, who imports OpenTelemetry, OS drivers and guest binaries, and test checks under RFC-0018.
x-afakt-id: 01mb7zaq6medss92a2rxn7em75
generated:
  by: antigravity/gemini
  at: "2027-01-01T06:35:00Z"
x-afakt-relations:
  part-of: [index.md]
tags: [observability, opentelemetry, go, layout]
sidebar: {label: Wiring in modules, order: 7}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Wiring telemetry in the module layout

[RFC-0018](../0018-module-layout/index.md) splits Go code into per-area modules under `internal/modules/`, shared runtime packages under `internal/platform/`, and thin program composition roots under `cmd/`. On `main`, `cmd/afakt-server-next/connections.go` already calls `telemetry.New(ctx, programName, version, lookup)`, but keeps only `providers.Stop` and hands nothing to modules, HTTP servers, or Temporal. Meanwhile, both `internal/platform/telemetry` and `internal/platform/retry` import `go.opentelemetry.io/otel/...` directly.

This page specifies how telemetry wires cleanly into RFC-0018 without leaking OpenTelemetry imports into modules or breaking layer checks.

![Module telemetry wiring diagram: only internal/platform/telemetry imports OpenTelemetry. Platform boundary wrappers for HTTP, retries, Temporal, command-line tools, and the database depend on it. The server builds a runtime in connections.go, registers each module's declarations in modules.go, and passes each module a scope and logger. Module declaration packages import only schema types with no SDK. Workflows can't import telemetry and use the Temporal logger only. CI compares YAML signal records with each module's declarations.](./wiring.d2)

## Who may import OpenTelemetry

**Proposal: only `internal/platform/telemetry` (and its test helper `internal/platform/telemetry/telemetrytest`) imports `go.opentelemetry.io/otel/...`.**

- `internal/platform/telemetry` owns:
  - SDK construction (`Runtime`), OpenTelemetry Protocol (OTLP) exporters for traces, metrics, and logs, `otelslog` bridged beside stderr (`observability-001`, `go-observability-002`), and unified deadline shutdown (`Stop`).
  - Typed wrapper primitives consumed by the boundary packages:
    - `HTTPMiddleware` -> used by `internal/platform/httpserver`. One middleware validates W3C `traceparent` to start the server span and write `Afakt-Trace-Id`. Before ending the span, it records `http.server.request.duration` and `http.server.active_requests` and emits `http.request.completed`. `internal/platform/problemdetails` reads the active `trace_id` from context instead of generating random bytes.
    - `TemporalInterceptor` -> used by `internal/platform/temporalworker`. It propagates headers and derives deterministic workflow span IDs from `IdempotencyKey`. It also strips raw external error text and lets long polling activities such as `FollowAgentLaunch` opt out of activity span emission.
    - `CallRecorder` -> used by `internal/platform/retry` (replaces direct OTel imports in `internal/platform/retry/telemetry.go` so `retry` keeps its `afakt.call.duration` behavior without importing OTel).
    - `CommandWrapper` -> used by `internal/platform/cli`. It starts a root span for the command-line tool and records validated flag types. For long-lived commands, it ends the span on attach, and on exit it flushes within 500 ms.
    - `DBRecorder` -> used by `internal/platform/database` (records `db.client.operation.duration` and database spans).
  - `Scope`, which modules use for domain spans, slow steps, metrics, and structured log events.
- `internal/platform/telemetry/schema` holds declaration value types (`SpanDef`, `CounterDef`, `HistogramDef`, `UpDownCounterDef`, `GaugeDef`, `LogEventDef`, `AttrDef`, `Enum[T]`, `Catalog`) with **zero** imports of `go.opentelemetry.io/otel/...`, so module declaration packages and docs tools link no OTel SDK.
- **`depguard` rule (RFC-0018 M23):** forbids `go.opentelemetry.io/otel` and `go.opentelemetry.io/otel/**` everywhere outside `internal/platform/telemetry/**`. That enforces [`observability-014`](../../../../../rules/engineering/observability.yaml#observability-014) at compile/lint time.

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
		"succeeded", "failed", "cancelled", "timed_out", "lost", "refused")

	LaunchSubmitSpan = schema.Span("agents.launch.submit", schema.KindInternal, "Q6")
	LaunchCollectSpan = schema.Span("agents.launch.collect", schema.KindInternal, "Q3")

	LaunchStartDuration = schema.Histogram(
		"afakt.agent.launch.start_duration", "s", schema.MediumBuckets, "Q3",
		HarnessAttr, ModeAttr,
	)

	LaunchEndedEvent = schema.LogEvent("agents.launch.ended", schema.LevelInfo, "Q1")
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

- **Imports (RFC-0018 M15):** `telemetry/` imports only its module's root and `internal/platform/telemetry/schema`.
- **Exported `All()` (RFC-0018 M10):** `test/layers/modules_test.go` adds `telemetry` to `declared` (`^(actions|alarms|faults|settings|telemetry)$`). The layer test then checks `All()` automatically.
- **Forbidden in `workflows/`:** `test/layers/modules_test.go` forbids `internal/workflows` from importing `telemetry/` or `internal/platform/telemetry` (as M16 forbids `settings/`), preventing non-deterministic spans or metrics during Temporal replay.
- **No free-form metric labels:** `schema.Histogram` and `schema.Counter` accept only `schema.LabelAttr` values (closed enums or explicitly capped sets). Passing an ID attribute or plain `string` doesn't compile.

## Program wiring and module dependencies

### In `cmd/<program>/connections.go`

`connect()` builds `*telemetry.Runtime` once from configuration and environment (`OTEL_EXPORTER_OTLP_ENDPOINT` overrides the configured collector address per `observability-004`). Without a configured collector, `telemetry.New` returns a valid no-op `*telemetry.Runtime` whose `Logger()` still writes structured logs to stderr (`observability-001`, `go-observability-004`).

```go
// cmd/afakt-server/connections.go
rt, err := telemetry.New(ctx, telemetry.Config{
	Service:     programName,
	Version:     version,
	Environment: cfg.Environment,
	InstanceID:  cfg.InstanceID, // omitted in afakt-workload and afakt-workload-proxy
	Endpoint:    cfg.TelemetryEndpoint,
	LookupEnv:   lookup,
})
```

`connections.close()` calls `c.telemetry.Stop(telemetryStopLimit)` **after** HTTP servers, Temporal workers, and background runners drain, flushing logs, traces, and metrics concurrently under one deadline with retries off (`go-observability-009`).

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

1. **Global name uniqueness.** If two modules declare the same metric name, span name, log event name, or custom attribute name, `For` returns an error before the server opens listeners.
2. **Pre-created metric instruments (`go-observability-008`).** `For` creates every counter, up-down counter, histogram, and gauge in `catalog` once at startup, never on a hot request path.
3. **Nil-safe fallback (`go-observability-004`).** If a unit test constructs a module with `Deps{Telemetry: nil}`, `New` substitutes `telemetry.NoopScope()` so tests without telemetry assertions don't need setup.
4. **No global providers.** Only `cmd/` builds `*telemetry.Runtime`. Modules never call `otel.GetTracerProvider()` or `slog.Default()`.

### Inside a module (`app`, `adapters`, `store`, `activities`)

Ordinary code logs through its injected `*slog.Logger` with `ctx`. When recording a declared span, slow step, metric, or log event, code uses its injected `*telemetry.Scope` and declared handles:

```go
// internal/modules/agents/internal/app/launch_run.go
ctx, end := r.tel.Start(ctx, agentstelemetry.LaunchCollectSpan,
	telemetry.Link(anchorTraceparent),
	telemetry.Attr(sharedtelemetry.AgentLaunchID, record.Launch.LaunchID),
)
defer func() { end(err) }()

r.tel.Event(ctx, agentstelemetry.LaunchEndedEvent,
	sharedtelemetry.AgentLaunchID.Value(record.Launch.LaunchID),
	agentstelemetry.OutcomeAttr.Value(result.Outcome),
)
```

`end(err)` inspects `faults.Of(err)`, sets `error.type` and span status when `err != nil` (`observability-013`), and then calls `span.End()`. Code can never forget `SetStatus` or leak raw `err.Error()` onto a span.

## OS drivers and guest binaries

### OS-specific telemetry (`osdrivers`)

Telemetry code tied to one operating system or hypervisor sits inside its `osdrivers` package:

- Host disk and memory collectors sit in `internal/platform/osdrivers/diskspace` and `internal/platform/osdrivers/memory`.
- Hypervisor boot, pause, snapshot, and stop spans (`workloads.vm.boot`, `workloads.vm.stop`) sit in `internal/modules/workloads/internal/osdrivers/{linux,macos,windows}/`.

Each driver accepts `*telemetry.Scope` (or a narrow callback interface) and emits declared handles from `workloads/telemetry` without importing OpenTelemetry.

### Guest binaries

Under RFC-0018 rule M28, `afakt-guest`, `afakt-guest-init`, and `afakt-entrypoint` have strict `linked_test` allowlists to keep guest binaries minimal. **Proposal:** none of those three binaries imports `internal/platform/telemetry` or links the OpenTelemetry SDK. `afakt-guest` parses `trace_id` from JSON-RPC `_meta.traceparent` with a small standalone parser (no OTel dependency), then writes `trace_id` on its structured JSON logs and echoes it on completion notifications (`workspace.hydrated`, `container.exited`). `afakt-workload-proxy` emits the OTLP spans for every guest RPC.

## How tests check it

| Check | Tool or package | What it proves |
| --- | --- | --- |
| Unit and module telemetry assertions | `internal/platform/telemetry/telemetrytest` | Provides an in-memory `Recorder` (`tracetest.SpanRecorder`, `metric.ManualReader`, log record capture) and `Recorder.Scope(catalog)` so module tests assert exact spans, Span Links, `len(span.Events) == 0`, metric data points, and log events without a collector |
| Single OTel importer (`observability-014`) | `depguard` in `.golangci.yml` | Refuses `go.opentelemetry.io/otel/...` outside `internal/platform/telemetry/...` |
| Logger discipline (`go-observability-001`, `observability-011`) | `sloglint` + custom analyzer | Refuses `slog.Default()`, non-`Context` log calls, non-constant log messages, and log-and-return error paths |
| Module layer rules | `//test/layers` (`modules_test.go`) | Verifies `telemetry/` exports `All()`, imports only root + `telemetry/schema`, and isn't imported by `workflows/` |
| Docs-to-code parity | `//docs:telemetry_test` | Compares every module's `All()` catalog against CUE-validated YAML records in `docs/src/telemetry/`, failing on any unlisted Go name or stale `built` YAML record |
| Secret-leak guard (`observability-010`) | Canary tests per API route and command-line tool command | Runs each handler and command with a known canary secret and fails if the canary appears in any recorded span, log, or metric |
| Collector failure safety (`observability-005`, `go-observability-009`) | `internal/platform/telemetry` tests | Verifies identical exit status and bounded shutdown when collector is absent, refusing, or stalled |

## Rule updates

Existing rules need small wording updates when the new `internal/platform/telemetry` package merges. The same change removes the old wording (`changes-001`).

1. [`observability-014`](../../../../../rules/engineering/observability.yaml#observability-014): clarify that `internal/platform/telemetry` is the only importer of OpenTelemetry packages and that each module emits its spans and metrics through declared `telemetry/` handles on `*telemetry.Scope`.
2. [`go-observability-004`](../../../../../rules/engineering/go/observability.yaml#go-observability-004): update constructor parameters from raw `TracerProvider` and `MeterProvider` to `*telemetry.Scope` (with `nil` falling back to `telemetry.NoopScope()`), because modules no longer import OpenTelemetry provider interfaces directly.
