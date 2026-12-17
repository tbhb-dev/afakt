---
description: The containers of afakt and the Go packages that build them.
generated:
  - role: generated
    harness: claude-code:2.1.351
    model: anthropic:claude-opus-5-5
    surface: cli
    at: "2026-12-17T14:25:39Z"
status: draft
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
| Store | `internal/adapter/outbound/store` | SQLite and Postgres adapters with the same migrations. The server opens SQLite in memory. |
| Guest init | `cmd/afakt-guest-init`, `internal/guest` | PID 1 in a guest. Sets up networking, prepares the git workspace, runs containers and serves control calls. |

`cmd/afakt` builds the single `afakt` binary. `internal/bootstrap/cli` chooses the server or the worker from the first argument.

## Level 2: layers

| Layer | Packages | Contents |
| --- | --- | --- |
| Domain | `internal/domain/*` | `workload` (workload, spec, lease, egress mode), `execution` (launch request, launch, workload), `llm` (credential profile, capacity window) and `port` (the interfaces adapters implement). |
| Application | `internal/app/workload` | `Session`: create, exec, start, signal, checkpoint, extend and terminate a workload, enforce lease deadlines and authorize port forwards. |
| Workflows | `internal/workflow`, `internal/workflow/activities` | `AgentDispatcher`, `AgentLauncher` and `WorkloadRelease`, and the `Agents` activities from `QueueLaunch` to `ReleaseWorkload`. |
| Inbound adapters | `internal/adapter/inbound/*` | `httpapi`, `webhook` and `otlp`. `cli` is a placeholder. |
| Outbound adapters | `internal/adapter/outbound/*` | `store`, `nats`, `oci` and `temporalserver` are built. `vmprovider` (the VM provider), `egress`, `netstack`, `cow`, `git`, `github`, `acp`, `cedar`, `llmauth` and `secretstore` are placeholders. |
| Support | `internal/support/*` | Placeholders for shared helpers. |

`.go-arch-lint.yml` declares each package as a component and checks the allowed dependencies between them.

## Not built yet

- A VM provider behind `port.VMProvider`. `internal/adapter/outbound/vmprovider/vmprovidertest` holds its contract tests and a process-based fake.
- The command-line interface beyond `server` and `worker`.
- The web UI application. `design/` holds its design system and Storybook.
