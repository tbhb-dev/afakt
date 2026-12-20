---
description: The main choices that shape afakt and the goals each one serves.
generated:
  - role: generated
    harness: claude-code:2.1.351
    model: anthropic:claude-opus-5-5
    surface: cli
    at: "2026-12-17T14:25:39Z"
status: draft
updated: "2026-12-17"
tags: [afakt, architecture]
title: Solution strategy
type: Architecture Overview
---

# 4. Solution strategy

| Goal | Approach |
| --- | --- |
| Isolation | Every agent run gets its own Linux microVM. The guest's PID 1 is `afakt-guest-init`, and the host controls it over one vsock connection. |
| Durability | Temporal workflows own each launch, from queueing to cleanup. Activities do the side effects, and the workflow history is the record of progress. |
| Operability | One `afakt` binary runs as the server or a worker. The server embeds Temporal, NATS, an OCI registry and SQLite, so a single process starts the whole system for development. |
| Evolvability | Hexagonal layers: the domain defines ports such as `VMProvider`, `Guest`, `AgentStore` and `EventBus`, and adapters implement them. `internal/bootstrap` wires each process. |
| API first | The public interface is REST and JSON under `/api/v1`. The web UI and the CLI are clients of the same API. |

## Technology choices

| Concern | Choice |
| --- | --- |
| Language | Go |
| Workflow engine | Temporal |
| Store | SQLite for a single machine, Postgres for shared use, with one schema |
| Events | An outbox in the store, fanned out over NATS |
| Guest transport | Length-prefixed frames over yamux on vsock |
| Guest workloads | containerd, driven by `ctr` inside the guest |
| Web UI | React and TypeScript, built from the design system in `design/` |

[Section 9](09-architecture-decisions.md) lists where each choice is recorded.
