---
description: The containers of afakt and the Go packages that build them.
generated:
  - role: generated
    harness: codex:0.177.4
    model: openai:gpt-6.3-astra
    effort: low
    surface: exec
    session: sha-256-64:18b0c27e4852f616
    at: "2026-12-18T00:53:45Z"
status: draft
updated: "2026-12-18"
tags: [afakt, architecture]
title: Building block view
type: Architecture Overview
---

# 5. Building block view

## Level 1: containers

The view `containers` in [workspace.dsl](workspace.dsl) shows the processes and stores inside afakt.

![Containers](diagrams/structurizr-containers.svg)

| Container | Code | Responsibility |
| --- | --- | --- |
| Server | `internal/bootstrap/server` | Serves HTTP, starts the embedded services and runs the `hello` and `agents` task queues. |
| Worker | `internal/bootstrap/worker` | Dials Temporal when `AFAKT_TEMPORAL_ADDRESS` is set and runs the `compute` task queue. |
| Temporal service | `internal/adapter/outbound/temporalserver` | An embedded development server with in-memory storage. |
| Message bus | `internal/adapter/outbound/nats` | An in-process NATS server with `Publish` and `Subscribe`. |
| OCI registry | `internal/adapter/outbound/oci` | A loopback registry on an ephemeral port with file storage. |
| Store | `internal/adapter/outbound/store` | SQLite for local use and Postgres for shared deployments. Both use the same schema. |
| Guest init | `cmd/afakt-guest-init`, `internal/guest` | PID 1 in a guest. Sets up networking, prepares the git workspace, runs containers and serves control calls. |

`cmd/afakt` builds the single `afakt` binary. `internal/bootstrap/cli` chooses the server or the worker from the first argument.

## Level 2: layers

| Layer | Packages | Contents |
| --- | --- | --- |
| Domain | `internal/domain/*` | `workload` (workload, spec, lease, egress mode), `execution` (launch request, launch, workload), `llm` (credential profile, capacity window) and `port` (the interfaces adapters implement). |
| Application | `internal/app/workload` | `Session`: create, exec, start, signal, checkpoint, extend and terminate a workload, enforce lease deadlines and authorize port forwards. |
| Workflows | `internal/workflow`, `internal/workflow/activities` | `AgentDispatcher`, `AgentLauncher` and `WorkloadRelease`, and the `Agents` activities from `QueueLaunch` to `ReleaseWorkload`. |
| Inbound adapters | `internal/adapter/inbound/*` | `httpapi`, `webhook`, `otlp` and `cli`. |
| Outbound adapters | `internal/adapter/outbound/*` | `store`, `nats`, `oci`, `temporalserver`, `vmprovider` (`port.VMProvider`), `egress`, `netstack`, `cow`, `git`, `github`, `acp`, `cedar`, `llmauth` and `secretstore`. |
| Support | `internal/support/*` | Shared helpers. |

`.go-arch-lint.yml` declares each package as a component and checks the allowed dependencies between them.
