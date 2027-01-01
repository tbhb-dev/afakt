---
type: RFC Page
title: Span tree of an agent run
description: The span tree of one agent launch against the destination architecture, covering linked phase traces for hours-long runs, worker restarts, guest HTTP session losses, and spans afakt can't emit.
x-afakt-id: 01mb7zaq6gfagvcbxc2486pyvr
generated:
  by: antigravity/gemini
  at: "2027-01-01T08:00:00Z"
x-afakt-relations:
  part-of: [index.md]
tags: [observability, opentelemetry, agents, workloads]
sidebar: {label: Span tree of a run, order: 3}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Span tree of an agent run

This page traces one agent run against afakt's destination design, building on the [module layout](../0018-module-layout/index.md) (including HTTP `api/guest/v1`), the [trust boundary of a workload](../0019-workload-trust-boundary/index.md) (`afakt-workload` supervisor plus sandboxed `afakt-workload-proxy`), [SPIFFE identities](../0023-spiffe-identities/index.md), [agent execution](../../engineering/architecture/agents/execution.md), [the workspace volume](../../engineering/architecture/workspaces/volume.md), and [workload storage](../../engineering/architecture/workloads/storage.md). Only `vmimage.*` spans exist on `main` today, and this RFC specifies every other span and propagation step below.

## Solving long-running work

On `main`, `internal/modules/agents/internal/workflows/launch.go` runs `agentLaunch` (`AgentLaunch`) with `CreateAgentWorkload` (`createTimeout = 1m`) and `FollowAgentLaunch` (`followTimeout = 24h`, `heartbeatTimeout = 30s`), while `Runner.Follow` in `internal/modules/agents/internal/app/launch_run.go` polls every second until the instance ends.

OpenTelemetry exports a span only when `span.End()` runs, and [How afakt records telemetry](../../engineering/architecture/observability/instrumentation.md#spans) caps spans at minutes. Keeping one root span open across `agentLaunch` or `FollowAgentLaunch` hides running work until completion and loses every open span on a restart. On two-hour sessions, it also hits the size limits of the trace backend.

### Durable anchor plus linked phase traces

1. **Durable anchor `traceparent` (planned, Decision 1 in [Overview](index.md#decisions)).** At admission (`agents.launch.submit`), `afakt-server` stores the active span's W3C `traceparent` string in `agent_launches` and copies it into `workload_instances` on creation. It survives restarts.
2. **Short, bounded phase traces with real parents (planned).** Each span has one enclosing parent span, or starts a new root with `trace.WithNewRoot()` and `trace.WithLinks` back to the anchor `SpanContext`. Sequential startup and teardown steps run as **sibling children** of `workloads.instance.start` and `workloads.instance.teardown`, never chained parent-to-child.
3. **Teardown context carried back to collection (planned, Decision 9 in [Overview](index.md#decisions)).** When `afakt-worker` finishes teardown, it includes `workloads.instance.teardown`'s `traceparent` in `POST /v1/workload-instances/{id}/end`, and `afakt-server` saves that context in a new `teardown_traceparent` column on `workload_instances` so `agents.launch.collect` links directly to both teardown (Trace 4) and the admission anchor (Trace 1).
4. **No long-lived wait spans (planned).** `FollowAgentLaunch` opts out of Temporal activity spans. State transitions (`agents.launch.queued`, `agents.launch.running`, `agents.launch.stopping`, `agents.launch.ended`) emit structured log events carrying the anchor `trace_id` and `afakt.agent_launch.id`.
5. **Temporal workflow replay safety (planned).** `agentLaunch` doesn't emit spans, logging only through `workflow.GetLogger(ctx)`. Short activities start fresh roots (`trace.WithNewRoot()`) linked to the anchor `SpanContext`.

## Phase trace diagrams

Each phase below is its own short trace. Trace 1 (`agents.launch.submit`) writes the durable anchor `traceparent`. Traces 2a, 2b, 3a, 3b, 4, and 5 each start a new root (`trace.WithNewRoot()`) with a Span Link (`trace.WithLinks`) back to that anchor `SpanContext`. Trace 5 (`agents.launch.collect`) also adds a second Span Link to Trace 4 (`workloads.instance.teardown`) through the planned `teardown_traceparent` column (**Decision 9**).

### Trace 1: admission (ms to s)

![Trace 1 (admission). The command-line tool starts afakt agent run and passes HTTP trace context to POST /api/v1/agent-tasks on afakt-server, which runs agents.launch.submit (storing the durable anchor context) and temporal.workflow.start (attaching the anchor header for links only).](./trace-admission.d2)

### Trace 2a: workload creation

Linked to Trace 1's anchor via `agent_launches` (or Temporal header for linking only).

![Trace 2a (workload creation). agents.launch.create_workload starts a fresh root linked to the admission anchor and calls workloads.instance.create, which copies the anchor trace context to the workload instance row.](./trace-create.d2)

### Trace 2b: placement and startup (s to min)

Linked to Trace 1's anchor via `workload_instances`.

![Trace 2b (placement and startup). workloads.scheduler.place starts a fresh root linked to the admission anchor and passes trace context to workloads.worker.claim on afakt-worker, which has sibling children for workloads.image.ensure, workloads.disks.prepare, and workloads.instance.start on afakt-workload. Instance start has sibling children for proxy start, VM boot, guest hello, workspace hydration, input write, container create, and container start, with workloads.guest.request.attempt as a child per HTTP attempt on guest calls.](./trace-startup.d2)

### Execution phase (minutes to hours, no long span)

During execution, state transitions emit immediate structured log events (`agents.launch.running`, `workloads.guest.session_lost`, `workloads.worker.adopted`, `agents.launch.stopping`) correlated to the anchor `trace_id`, while individual model requests and egress or `exec` calls each start their own short linked trace.

#### Trace 3a: model request (s to min)

Linked to Trace 1's anchor via the supervisor-proxy pipe at launch bind.

![Trace 3a (model request). models.door.request starts a fresh root linked to the admission anchor in the proxy (sent to the server on workload/v1) and sends HTTP/2 trace context to models.gateway.request on afakt-server, which has children for models.token.refresh (when due) and models.upstream.call (with no outbound trace header).](./trace-model-request.d2)

#### Trace 3b: egress and exec

`workloads.proxy.egress` starts a fresh root linked to Trace 1's anchor. `workloads.guest.exec` continues its caller request and links to Trace 1's anchor.

![Trace 3b (egress and exec). workloads.proxy.egress records brokered or tunneled egress as a linked root in the proxy, and workloads.guest.exec calls POST /v1/execs with child workloads.guest.request.attempt spans per HTTP attempt.](./trace-egress-exec.d2)

### Trace 4: teardown (s to min)

Triggered when `afakt-workload-proxy`'s `GET /v1/containers/{name}/exit` call returns and emits the `workloads.container.exited` log event. Linked to Trace 1's anchor. Its root `traceparent` returns to `afakt-server` in `POST /v1/workload-instances/{id}/end` (**Decision 9**).

![Trace 4 (teardown). Log event workloads.container.exited on return of GET /v1/containers/{name}/exit triggers workloads.instance.teardown on afakt-worker (linked to the admission anchor). Teardown has sibling children for workspaces.extract, workloads.output.collect, workloads.vm.stop (which asks the proxy over the pipe to call POST /v1/shutdown as a child workloads.guest.request.attempt span, then stops the VMM), and workloads.disks.save after unmount.](./trace-teardown.d2)

### Trace 5: collection

Linked to both Trace 1's anchor (from `agent_launches`) and Trace 4's `teardown_traceparent` (from `workload_instances`, **Decision 9**).

![Trace 5 (collection). agents.launch.collect starts a fresh root linked to both the admission anchor and teardown, with child agents.launch.conclude on afakt-server.](./trace-collection.d2)

## Complete span table

Every span attaches `afakt.agent_launch.id` once created (plus `afakt.workload.id` and `afakt.workload.instance.id` once bound). For spans of `afakt-workload-proxy`, the sandboxed proxy writes compact structured records and sends them to the server on `workload/v1`, which records them ([Wiring in modules](module-wiring.md#guest-and-sandboxed-binaries-m28)).

| Span name | Emitting program | How the trace propagates | Parent or link | Typical duration | Can emit? |
| --- | --- | --- | --- | --- | --- |
| `afakt agent run` | `afakt` | Root span started by the command-line tool wrapper | Root (Trace 1) | ms to s (ends when accepted or wait attaches) | Planned (command-line tool wrapper) |
| `POST /api/v1/agent-tasks` (`POST /api/v1/agent-launch-requests` on `main`) | `afakt-server` | Inbound HTTP `traceparent` header (validated before continuing) | Child of command-line tool span | ms to s | Planned (HTTP wrapper) |
| `agents.launch.submit` | `afakt-server` | In-process `context.Context` | Child of HTTP span (records anchor) | ms | Planned |
| `temporal.workflow.start` | `afakt-server` | In-process `context.Context` (attaches anchor `traceparent` in Temporal headers for links) | Child of `agents.launch.submit` | ms | Planned |
| `agents.launch.create_workload` | `afakt-server` | Starts fresh root (`trace.WithNewRoot()`). Reads anchor `traceparent` from `agent_launches` (or Temporal header) as Span Link only | Root of Trace 2a, linked to anchor | ms to s | Planned |
| `workloads.instance.create` | `afakt-server` | In-process `context.Context` (copies anchor `traceparent` to `workload_instances`) | Child of `agents.launch.create_workload` | ms | Planned |
| `workloads.scheduler.place` | `afakt-server` | Starts fresh root (`trace.WithNewRoot()`). Reads anchor `traceparent` from `workload_instances` | Root of Trace 2b, linked to anchor | ms | Planned |
| `workloads.worker.claim` | `afakt-worker` | `traceparent` field in worker API claim response | Child of `workloads.scheduler.place` | s to min | Planned |
| `workloads.image.ensure` | `afakt-worker` | In-process `context.Context` (children: `vmimage.resolve`, `vmimage.pull` via `retry`) | Child of `workloads.worker.claim` | ms to min | Partial (`vmimage.*` exists on `main` for local workloads) |
| `workloads.disks.prepare` | `afakt-worker` | In-process `context.Context` (system, scratch, workspace, home templates) | Child of `workloads.worker.claim` | ms to s | Planned |
| `workloads.instance.start` | `afakt-workload` | `traceparent` in supervisor start record written by worker | Child of `workloads.worker.claim` | s to min | Planned |
| `workloads.proxy.start` | `afakt-workload` | In-process `context.Context` | Child of `workloads.instance.start` | ms to s | Planned |
| `workloads.vm.boot` | `afakt-workload` (`osdrivers`) | In-process `context.Context` in hypervisor driver (`vz`, `cloud_hypervisor`, `firecracker`, `hcs`) | Child of `workloads.instance.start` | s | Planned |
| `workloads.guest.hello` | `afakt-workload-proxy` | `traceparent` of `workloads.instance.start` sent on supervisor-proxy pipe, waiting for `POST /v1/hello` | Child of `workloads.instance.start` | ms to s | Planned |
| `workspaces.hydrate` | `afakt-workload-proxy` | Parent `traceparent` from `workloads.instance.start`, calling `POST /v1/workspace/hydrate` | Child of `workloads.instance.start` | s to min | Planned |
| `workloads.input.write` | `afakt-workload-proxy` | Parent `traceparent` from `workloads.instance.start`, streaming input over `api/guest/v1` | Child of `workloads.instance.start` | ms to s | Planned |
| `workloads.container.create` | `afakt-workload-proxy` | Parent `traceparent` from `workloads.instance.start`, calling `POST /v1/containers` | Child of `workloads.instance.start` | ms to s | Planned |
| `workloads.container.start` | `afakt-workload-proxy` | Parent `traceparent` from `workloads.instance.start`, calling `POST /v1/containers/{name}/start` (starts harness as PID 1 via `containerd`) | Child of `workloads.instance.start` | ms to s | Planned |
| `workloads.guest.request.attempt` | `afakt-workload-proxy` | One HTTP attempt via `internal/guestclient`, sending a W3C `traceparent` HTTP header on `api/guest/v1` | Child of enclosing guest-calling span (`workspaces.hydrate`, `workloads.input.write`, `workloads.container.create`, `workloads.container.start`, `workloads.guest.exec`, `workspaces.extract`, `workloads.vm.stop` for `POST /v1/shutdown`) | ms to min | Planned |
| `models.door.request` | `afakt-workload-proxy` | Starts fresh root (`trace.WithNewRoot()`). Reads anchor `traceparent` from supervisor-proxy pipe at launch bind | Root of Trace 3a, linked to anchor | s to min | Planned |
| `models.gateway.request` | `afakt-server` | Outer HTTP/2 `traceparent` header on `POST /v1/llm/requests` | Child of `models.door.request` | s to min | Planned |
| `models.token.refresh` | `afakt-server` | In-process `context.Context` (runs only when credential refresh is due) | Child of `models.gateway.request` | s | Planned |
| `models.upstream.call` | `afakt-server` | In-process `context.Context` (**never** sends `traceparent` upstream) | Child of `models.gateway.request` | s to min | Planned |
| `workloads.proxy.egress` | `afakt-workload-proxy` | Starts fresh root (`trace.WithNewRoot()`). Reads anchor `traceparent` from supervisor-proxy pipe | Root of Trace 3b, linked to anchor | ms to min | Planned |
| `workloads.guest.exec` | `afakt-workload-proxy` | Inbound API `traceparent` -> `POST /v1/execs` (`exec` via `containerd`) | Child of caller request, linked to anchor | ms to min | Planned |
| `workloads.worker.adopt` | `afakt-worker` | Starts fresh root (`trace.WithNewRoot()`). Reads anchor `traceparent` from server re-claim response or supervisor record | Standalone span, linked to anchor | ms to s | Planned |
| `workloads.instance.teardown` | `afakt-worker` | Starts fresh root (`trace.WithNewRoot()`). Reads anchor `traceparent` from supervisor or server state and passes its own `traceparent` to `afakt-workload` on the control socket. Returns it in `POST /v1/workload-instances/{id}/end` | Root of Trace 4, linked to anchor | s to min | Planned |
| `workspaces.extract` | `afakt-workload-proxy` | `traceparent` of `workloads.instance.teardown` passed via supervisor-proxy pipe, calling `POST /v1/workspace/diff` (or archive) | Child of `workloads.instance.teardown` | s to min | Planned |
| `workloads.output.collect` | `afakt-workload` | `traceparent` of `workloads.instance.teardown` from control socket | Child of `workloads.instance.teardown` | ms to s | Planned |
| `workloads.vm.stop` | `afakt-workload` (`osdrivers`) | `traceparent` of `workloads.instance.teardown` from control socket. Because only the proxy talks to the guest (RFC-0019), `afakt-workload` asks `afakt-workload-proxy` over the supervisor-proxy pipe to call `POST /v1/shutdown` (emitted as a child `workloads.guest.request.attempt` span), then stops the VMM once the guest confirms disks saved | Child of `workloads.instance.teardown` | ms to s | Planned |
| `workloads.disks.save` | `afakt-worker` | In-process `context.Context` (runs after `workloads.vm.stop` confirms disks unmounted) | Child of `workloads.instance.teardown` | s to min | Planned |
| `agents.launch.collect` | `afakt-server` | Starts fresh root (`trace.WithNewRoot()`). Reads anchor `traceparent` from `agent_launches` and `teardown_traceparent` from `workload_instances` (when present) | Root of Trace 5 (linked to anchor and Trace 4) | ms to s | Planned |
| `agents.launch.conclude` | `afakt-server` | In-process `context.Context` | Child of `agents.launch.collect` | ms | Planned |
| `invoke_agent {gen_ai.agent.name}` / `execute_tool {gen_ai.tool.name}` | `afakt-server` (Agent Client Protocol (ACP) client) | Anchor `traceparent` from `agent_launches` row | Linked to anchor (ACP mode only) | s to min | Later (ACP) |
| Harness turns, tool calls, and model calls, in the harness's own names | Claude Code or Codex in the guest | The intake stamps the launch's IDs | Found by `afakt.agent_launch.id` | ms to min | Planned, on the critical path ([harness telemetry](semantic-conventions.md#harness-telemetry)) |
| Turns and tool calls of `agy` and `agy acp`, from agy itself | Not known yet | Not known yet | Not known yet | Not known yet | Open: a trial and a proposal of its own ([agy](semantic-conventions.md#harness-telemetry)) |
| **Inner HTTP inside open-egress Transport Layer Security (TLS)** | None | Proxy tunnels opaque TLS without decrypting | None | None | **No** (see below) |
| **Guest kernel and hypervisor internals** | None | Host driver sees only VMM lifecycle calls | None | None | **No** (see below) |
| **Model provider internal execution** | None | No `traceparent` leaves afakt (`observability-015`) | None | None | **No** (see below) |

### What nothing in afakt can emit

Some operations fall outside afakt's reach by design. Listing them prevents later work from breaking security or harness rules.

1. **Harness turns and tool calls, from outside:** the harness runs unaltered inside the container as PID 1 (or as a child of the launcher with a terminal), and `exec` runs through `containerd`. afakt's own instrumentation sees container start, container exit (`workloads.container.exited`), stdout and stderr bytes, and outbound model or egress requests, and never a turn or a tool call. [Harness telemetry](semantic-conventions.md#harness-telemetry) reports those for Claude Code and Codex, in headless mode too. In ACP mode, afakt's ACP client adds spans of its own. A new trial and a proposal of their own are to give `agy` and `agy acp` telemetry on parity with the other two.
2. **Direct TLS traffic:** outside `llm.afakt.internal` and brokered credential destinations, `afakt-workload-proxy` tunnels raw TCP `CONNECT` streams without decrypting TLS. It records `workloads.proxy.egress` with destination host, port, decision, and bytes transferred. Inner HTTP paths remain opaque.
3. **Guest kernel and hypervisor internals:** drivers under `osdrivers` time `workloads.vm.boot`, pause, snapshot, and `workloads.vm.stop`. Boot phases inside the guest kernel before `hello` remain unseen.
4. **Provider internals:** rule `observability-015` forbids sending afakt's `traceparent` to external providers. The gateway ends its trace at `models.upstream.call`.

## Worker restarts and supervisor re-adoption

A workload supervisor (`afakt-workload`) and its proxy (`afakt-workload-proxy`) keep running when `afakt-worker` restarts. When a new `afakt-worker` process starts, it claims its durable reservation and re-adopts running supervisors with a new owner epoch. Planned telemetry behavior across a worker restart:

- **Lost in-flight worker spans are acceptable.** When the old `afakt-worker` process exits, any open span inside it (such as an interrupted `workloads.worker.claim`) vanishes with it.
- **Supervisor and proxy spans continue uninterrupted.** Both processes keep the launch's durable anchor `traceparent` from their start record, `afakt-workload` keeps exporting its own over its collector route, and the proxy keeps sending its linked model and egress traces on `workload/v1`.
- **Re-adoption gets its own span and log event.** The restarted worker emits `workloads.worker.adopt` (linked to the anchor `SpanContext` fetched from the server or supervisor state) and a `workloads.worker.adopted` info log event with `afakt.worker.owner_epoch` and `afakt.workload.instance.id`.
- **Re-adoption of an already-ended supervisor** transitions directly to Trace 4 (`workloads.instance.teardown` with its children `workloads.vm.stop`, `workloads.disks.save`, and `teardown_traceparent` on the end report), linked to the same anchor `traceparent`, so collection never loses its trace link across a worker crash.

## Guest control session loss and replay

The HTTP/2 connection between `afakt-guest` (`internal/httpapi/guest`) and `afakt-workload-proxy` (`internal/guestclient`) can drop and redial within the guest's 30-second watchdog window while tasks and `containerd` keep running. Planned telemetry behavior on session loss:

- **Outer logical span plus child spans per HTTP attempt.** For every recorded guest HTTP call (`POST /v1/workspace/hydrate`, `POST /v1/containers`, `POST /v1/containers/{name}/start`, `POST /v1/workspace/diff`, `POST /v1/shutdown`), `afakt-workload-proxy` records one outer span (such as `workspaces.hydrate`) and one child `workloads.guest.request.attempt` span per HTTP attempt (tagged with `http.request.method`, `http.route`, and `http.response.status_code`).
- **On session drop:** every active `workloads.guest.request.attempt` span ends on socket teardown (within 100 ms, never waiting for the full request timeout) with `error.type = "guest_session_lost"`. The proxy emits a `workloads.guest.session_lost` warn log event with `afakt.workload.boot_id`.
- **On redial with the same `boot_id`:** the proxy emits a `workloads.guest.session_reconnected` info log event (with `afakt.workload.guest_starts`) and sends `PUT /v1/clock`. It then replays idempotent or deduplicated requests under a new `workloads.guest.request.attempt` child span with a fresh HTTP `traceparent` header under the same outer trace. If the replay succeeds, the outer span ends with status `OK` (`observability-013`), while the dropped attempt remains in the trace as a failed child span.
- **On watchdog expiry (30 s) or new `boot_id` (reboot):** the outer span ends at once with status `Error` and `error.type = "guest_lost"` or `"guest_rebooted"`, paired with an error log event.
- **On quarantine sever:** every open outer span ends at once with `error.type = "quarantined"`, and the supervisor stops accepting guest dials.

## Guest programs and HTTP trace propagation

Approved [RFC-0018](../0018-module-layout/api.md#the-guest) makes `api/guest/v1` an ordinary HTTP API served by `internal/httpapi/guest` and called by `internal/guestclient`. That API is already on `main`, while older architecture text in `vm-control-api.md` still describes JSON-RPC.

Under this planned design, `afakt-guest` doesn't link the OpenTelemetry SDK ([Wiring in modules](module-wiring.md#guest-and-sandboxed-binaries-m28)). Instead, `internal/guestclient` sends standard W3C **`traceparent` and `tracestate` HTTP request headers** on every `api/guest/v1` call, and `afakt-guest` parses `trace_id` from the `traceparent` header with a small standalone parser (zero OpenTelemetry imports) and writes `trace_id` onto its structured JSON log lines. The guest posts nothing when a container exits. `afakt-workload-proxy` calls `GET /v1/containers/{name}/exit` and waits for the response. The proxy already has the launch anchor and correlates `workloads.container.exited` without bundling an OpenTelemetry Protocol (OTLP) exporter inside the microVM.
