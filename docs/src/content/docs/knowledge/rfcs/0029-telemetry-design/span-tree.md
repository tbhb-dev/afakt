---
type: RFC Page
title: Span tree of an agent run
description: The span tree of one agent launch against the destination architecture, covering linked phase traces for hours-long runs, worker restarts, guest session losses, and spans afakt can't emit.
x-afakt-id: 01mb7zaq6gfagvcbxc2486pyvr
generated:
  by: antigravity/gemini
  at: "2027-01-01T06:35:00Z"
x-afakt-relations:
  part-of: [index.md]
tags: [observability, opentelemetry, agents, workloads]
sidebar: {label: Span tree of a run, order: 3}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Span tree of an agent run

This page traces one agent run against afakt's destination design, building on the [module layout](../0018-module-layout/index.md), the [trust boundary of a workload](../0019-workload-trust-boundary/index.md) (`afakt-workload` supervisor plus sandboxed `afakt-workload-proxy`), [SPIFFE identities](../0023-spiffe-identities/index.md), [agent execution](../../engineering/architecture/agents/execution.md), [the workspace volume](../../engineering/architecture/workspaces/volume.md), and [workload storage](../../engineering/architecture/workloads/storage.md). Notes below mark where `main` differs today.

![Span tree of one agent run split into four short phases linked back to the admission anchor trace. Admission starts in the command-line tool and server workflow start. Startup covers workload creation, scheduling, worker claim, image pull, disk setup, proxy start, VM boot, guest hello, workspace hydration, input write, and container start. During execution, afakt emits immediate log events plus separate short traces for each model request and brokered egress or exec call, while noting that headless harness turns and direct Transport Layer Security contents aren't emitted. Teardown covers workspace extraction, output collection, disk save, VM stop, and launch conclusion.](./run-span-tree.d2)

## Solving long-running work

On `main`, `internal/modules/agents/internal/workflows/launch.go` runs `agentLaunch` with `CreateAgentWorkload` (`createTimeout = 1m`) and `FollowAgentLaunch` (`followTimeout = 24h`, `heartbeatTimeout = 30s`), while `Runner.Follow` in `internal/modules/agents/internal/app/launch_run.go` polls every second until the instance ends.

OpenTelemetry exports a span only when `span.End()` runs, and [How afakt records telemetry](../../engineering/architecture/observability/instrumentation.md#spans) caps spans at minutes. Keeping one root span open across `agentLaunch` or `FollowAgentLaunch` causes three problems:

1. **Invisible while running.** Operators asking “where's this run now?” see nothing until hours later.
2. **Lost on crash or restart.** When `afakt-server` or `afakt-worker` restarts mid-run, every open in-memory span vanishes at once.
3. **Oversize traces.** A two-hour session can issue hundreds of model requests and thousands of egress connections. Parenting them all under one trace hits backend span and byte limits.

### Proposed model: durable anchor plus linked phase traces

1. **Durable anchor `traceparent`.** At admission (`agents.launch.submit`), `afakt-server` stores the active span's W3C `traceparent` string in `agent_launches` and copies it into `workload_instances` on creation. It survives restarts.
2. **Short, bounded phase traces.** Each phase runs in its own trace (milliseconds to minutes) with an OpenTelemetry **Span Link** (`trace.WithLinks`) back to the launch anchor `SpanContext`. Every span includes `afakt.agent_launch.id` (plus `afakt.workload.id` and `afakt.workload.instance.id` once bound), so querying by `afakt.agent_launch.id` returns every phase trace and log event in order.
3. **No long-lived wait spans.** `FollowAgentLaunch` (and later `WaitRunning` or `AwaitEnd`) doesn't keep a span open while waiting. State transitions (`agents.launch.queued`, `agents.launch.running`, `agents.launch.stopping`, `agents.launch.ended`) emit structured log events with the anchor `trace_id` and `afakt.agent_launch.id`. When `Runner.finish` runs, it starts the short `agents.launch.collect` span linked to the anchor.
4. **Temporal workflow replay safety.** The workflow function `agentLaunch` doesn't emit spans and logs only through `workflow.GetLogger(ctx)`. Short activities get activity spans from the Temporal interceptor. Long polling activities opt out.

## Complete span table

Every span records `afakt.agent_launch.id` once the server creates the launch (plus `afakt.workload.id` and `afakt.workload.instance.id` once the instance exists). The table marks whether afakt can emit each span today or in the destination design.

| Span name | Emitting program | How the trace propagates | Parent or link | Typical duration | Can emit? |
| --- | --- | --- | --- | --- | --- |
| `afakt agent run` | `afakt` | Root span started by the command-line tool wrapper | Root (Trace 1) | ms to s (ends when accepted or wait attaches) | Planned (command-line tool wrapper) |
| `POST /api/v1/agent-tasks` (`POST /api/v1/agent-launch-requests` on `main`) | `afakt-server` | Inbound HTTP `traceparent` header (validated before continuing) | Child of command-line tool span | ms to s | Planned (HTTP wrapper) |
| `agents.launch.submit` | `afakt-server` | In-process `context.Context` | Child of HTTP span (records anchor) | ms | Planned |
| `temporal.workflow.start` | `afakt-server` | In-process `context.Context` -> Temporal headers | Child of `agents.launch.submit` | ms | Planned |
| `agents.launch.create_workload` | `afakt-server` | Temporal activity header (linked to anchor) | Root of Trace 2, linked to anchor | ms to s | Planned |
| `workloads.instance.create` | `afakt-server` | In-process `context.Context` | Child of `agents.launch.create_workload` | ms | Planned |
| `workloads.scheduler.place` | `afakt-server` | Anchor `traceparent` from `workload_instances` row | Linked to `workloads.instance.create` | ms | Planned |
| `workloads.worker.claim` | `afakt-worker` | `traceparent` field in worker API claim response | Child of `workloads.scheduler.place` (or linked to anchor) | s to min | Planned |
| `workloads.image.ensure` | `afakt-worker` | In-process `context.Context` (children: `vmimage.resolve`, `vmimage.pull` via `retry`) | Child of `workloads.worker.claim` | ms to min | Partial (`vmimage.*` exists on `main` for local workloads) |
| `workloads.disks.prepare` | `afakt-worker` | In-process `context.Context` (system, scratch, workspace, home templates) | Child of `workloads.worker.claim` | ms to s | Planned |
| `workloads.proxy.start` | `afakt-workload` | `traceparent` in supervisor start record written by worker | Child of `workloads.worker.claim` | ms to s | Planned |
| `workloads.vm.boot` | `afakt-workload` (`osdrivers`) | In-process `context.Context` in hypervisor driver (`vz`, `cloud_hypervisor`, `firecracker`, `hcs`) | Child of `workloads.proxy.start` | s | Planned |
| `workloads.guest.hello` | `afakt-workload-proxy` | `traceparent` sent over supervisor-proxy pipe | Child of `workloads.vm.boot` | ms to s | Planned |
| `workspaces.hydrate` | `afakt-workload-proxy` | In-process `context.Context` -> guest JSON-RPC `_meta.traceparent` (`workspace.hydrate`) | Child of `workloads.guest.hello` | s to min | Planned |
| `workloads.input.write` | `afakt-workload-proxy` | In-process `context.Context` -> guest JSON-RPC `_meta.traceparent` (`input.write`) | Child of `workspaces.hydrate` | ms to s | Planned |
| `workloads.container.create` | `afakt-workload-proxy` | In-process `context.Context` -> guest JSON-RPC `_meta.traceparent` (`container.create`) | Child of `workloads.input.write` | ms to s | Planned |
| `workloads.container.start` | `afakt-workload-proxy` | In-process `context.Context` -> guest JSON-RPC `_meta.traceparent` (`container.start`, where the guest starts the harness as PID 1 via `containerd`) | Child of `workloads.container.create` | ms to s | Planned |
| `models.door.request` | `afakt-workload-proxy` | Anchor `traceparent` passed on supervisor-proxy pipe at launch bind | Root of Trace 3a, linked to anchor | s to min | Planned |
| `models.gateway.request` | `afakt-server` | Outer HTTP/2 `traceparent` header on `POST /v1/llm/requests` | Child of `models.door.request` | s to min | Planned |
| `models.token.refresh` | `afakt-server` | In-process `context.Context` (runs only when credential refresh is due) | Child of `models.gateway.request` | s | Planned |
| `models.upstream.call` | `afakt-server` | In-process `context.Context` (**never** sends `traceparent` upstream) | Child of `models.gateway.request` | s to min | Planned |
| `workloads.proxy.egress` | `afakt-workload-proxy` | Anchor `traceparent` from supervisor-proxy pipe | Root of Trace 3b, linked to anchor | ms to min | Planned |
| `workloads.guest.exec` | `afakt-workload-proxy` | Inbound API `traceparent` -> guest JSON-RPC `_meta.traceparent` (`exec` via `containerd`) | Child of caller request, linked to anchor | ms to min | Planned |
| `workloads.worker.adopt` | `afakt-worker` | Anchor `traceparent` from server re-claim response and supervisor record | Standalone span, linked to anchor | ms to s | Planned |
| `workspaces.extract` | `afakt-workload-proxy` | Anchor `traceparent` -> guest JSON-RPC `_meta.traceparent` (`workspaceDiff` or `workspace.archive`) | Root of Trace 4, linked to anchor | s to min | Planned |
| `workloads.output.collect` | `afakt-workload` | `traceparent` from proxy message over supervisor-proxy pipe | Child of `workspaces.extract` (or sibling under Trace 4) | ms to s | Planned |
| `workloads.disks.save` | `afakt-worker` | `traceparent` from completion notice on the control socket | Child of Trace 4 | s to min | Planned |
| `workloads.vm.stop` | `afakt-workload` (`osdrivers`) | `traceparent` from stop call on the control socket | Child of Trace 4 | ms to s | Planned |
| `agents.launch.collect` | `afakt-server` | Anchor `traceparent` from `agent_launches` row | Linked to Trace 4 and anchor | ms to s | Planned |
| `agents.launch.conclude` | `afakt-server` | In-process `context.Context` | Child of `agents.launch.collect` | ms | Planned |
| `gen_ai.invoke_agent` / `gen_ai.execute_tool` | `afakt-server` (Agent Client Protocol (ACP) client) | Anchor `traceparent` from `agent_launches` row | Linked to anchor (ACP mode only) | s to min | Later (ACP) |
| **Headless harness turns and internal tool calls** | None | Harness is unaltered vendor binary running as PID 1 | None | None | **No** (see below) |
| **Inner HTTP inside open-egress Transport Layer Security (TLS)** | None | Proxy tunnels opaque TLS without decrypting | None | None | **No** (see below) |
| **Guest kernel and hypervisor internals** | None | Host driver sees only VMM lifecycle calls | None | None | **No** (see below) |
| **Model provider internal execution** | None | No `traceparent` leaves afakt (`observability-015`) | None | None | **No** (see below) |

### What nothing in afakt can emit

Some operations fall outside afakt's reach by design. Listing them prevents later work from breaking security or harness rules.

1. **Headless harness turns and tool calls:** the harness runs unaltered inside the container as PID 1 (or as a child of the launcher with a terminal), and `exec` runs through `containerd`. afakt sees container start, container exit (`container.exited`), stdout and stderr bytes, and outbound model or egress requests, and never internal reasoning turns or tool calls in headless mode. Per-turn and per-tool spans exist only in ACP mode (from afakt's ACP client) or if the operator approves harness OpenTelemetry Protocol (OTLP) later.
2. **Direct TLS traffic:** outside `llm.afakt.internal` and brokered credential destinations, `afakt-workload-proxy` tunnels raw TCP `CONNECT` streams without decrypting TLS. It records `workloads.proxy.egress` with destination host, port, decision, and bytes transferred. Inner HTTP paths remain opaque.
3. **Guest kernel and hypervisor internals:** drivers under `osdrivers` time `workloads.vm.boot`, pause, snapshot, and `workloads.vm.stop`. Boot phases inside the guest kernel before `hello` remain unseen.
4. **Provider internals:** rule `observability-015` forbids sending afakt's `traceparent` to external providers. The gateway ends its trace at `models.upstream.call`.

## Worker restarts and supervisor re-adoption

A workload supervisor (`afakt-workload`) and its proxy (`afakt-workload-proxy`) keep running when `afakt-worker` restarts. When a new `afakt-worker` process starts, it claims its durable reservation and re-adopts running supervisors with a new owner epoch:

- **Lost in-flight worker spans are acceptable.** When the old `afakt-worker` process exits, any open span inside it (such as an interrupted `workloads.worker.claim`) vanishes with it.
- **Supervisor and proxy spans continue uninterrupted.** Both processes read the launch's durable anchor `traceparent` from their start record and keep emitting linked model, egress, and teardown traces directly to the collector path.
- **Re-adoption gets its own span and log event.** The restarted worker emits `workloads.worker.adopt` (linked to the anchor `SpanContext` fetched from the server or supervisor state) and a `workloads.worker.adopted` info log event with `afakt.worker.owner_epoch` and `afakt.workload.instance.id`.
- **Re-adoption of an already-ended supervisor** transitions directly to Trace 4 (`workloads.disks.save`, `workloads.vm.stop`), linked to the same anchor `traceparent`, so collection never loses its trace link across a worker crash.

## Guest control session loss and replay

The HTTP/2 control stream between the guest and proxy can drop and redial within the guest's 30-second watchdog window while tasks and `containerd` keep running:

- **Outer recorded RPC span plus per-attempt child spans.** For every recorded guest RPC (`workspace.hydrate`, `container.create`, `container.start`, `workspaceDiff`), `afakt-workload-proxy` starts one outer span (such as `workspaces.hydrate`) and one child `workloads.guest.rpc.attempt` span per wire transmission.
- **On session drop:** every active `workloads.guest.rpc.attempt` span ends on socket teardown (within 100 ms, never waiting for the full RPC timeout) with `error.type = "guest_session_lost"`. The proxy emits a `workloads.guest.session_lost` warn log event with `afakt.workload.boot_id`.
- **On redial with the same `boot_id`:** the proxy emits a `workloads.guest.session_reconnected` info log event (with `afakt.workload.guest_starts`), then runs `syncClock` and replays recorded calls under a new `workloads.guest.rpc.attempt` child span using the same `_meta.traceparent`. If the replay succeeds, the outer span ends with status `OK` (`observability-013`), while the dropped attempt remains in the trace as a failed child span.
- **On watchdog expiry (30 s) or new `boot_id` (reboot):** the outer span ends at once with status `Error` and `error.type = "guest_lost"` or `"guest_rebooted"`, paired with an error log event.
- **On quarantine sever:** every open outer span ends at once with `error.type = "quarantined"`, and the proxy stops accepting guest dials.

## Guest programs and trace propagation

`afakt-guest` doesn't link the OpenTelemetry SDK ([Wiring in modules](module-wiring.md#guest-binaries)). Instead, `afakt-workload-proxy` injects `_meta.traceparent` and `_meta.tracestate` into every JSON-RPC call on the guest control stream. `afakt-guest` copies `trace_id` from `_meta.traceparent` into its structured JSON log lines and echoes it on asynchronous notifications such as `workspace.hydrated` and `container.exited`, allowing the proxy to attach the right trace context to completion events and Trace 4 without bundling an OTLP exporter inside the microVM.
