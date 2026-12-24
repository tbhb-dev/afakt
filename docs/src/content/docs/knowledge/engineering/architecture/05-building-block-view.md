---
description: The containers of afakt, the components of the server, worker, supervisor, proxy, and guest, and the package layers that build them.
generated:
  - role: generated
    harness: claude-code:2.1.330
    model: anthropic:claude-sonnet-5-6
    effort: high
    surface: sdk-cli
    session: sha-256-64:62a5b28813a5f903
    at: "2026-12-24T02:47:06Z"
status: draft
updated: "2026-12-24"
tags: [afakt, architecture]
title: Building block view
type: Architecture Overview
sidebar: {order: 5}
---

# 5. Building block view

## Containers (level 1)

The view `containers` in [workspace.dsl](workspace.dsl) shows the processes and stores inside afakt.

![Containers](diagrams/structurizr-containers.svg)

The split into the programs `afakt-server` and `afakt-worker` is still a plan. Today, the one program `afakt` runs both the server and the worker, each with a command of its own, and the server doesn't start a worker.

| Container | Responsibility |
| --- | --- |
| Command-line tool | `afakt`, the command that people use. Its client commands call the API over the local socket or through the ingress gateway. `afakt server start` and `afakt worker start` start the programs `afakt-server` and `afakt-worker` from the same folder. As a direction, `afakt workload` commands also take `--local`, which runs a workload on this machine without the server, a worker, or Temporal. |
| Web UI | The dashboard, a single-page app the server embeds and serves. It watches events and attaches to sessions through the API. |
| Server | `afakt-server`, the control plane. It serves the API and the web UI and ends the worker and supervisor links. It manages sessions and runs the LLM and Model Context Protocol (MCP) gateways. It admits every operation with Cedar. It never starts a worker. |
| Worker | `afakt-worker`, on each machine that runs workloads. On the server's own machine, it's the same program and joins in the same way. It runs agent launcher activities and keeps the artifact cache and warm guests. It also starts and adopts workload supervisors. |
| Workload supervisor | `afakt-workload`, one process per workload, separate from the worker so it keeps running through worker restarts. It manages the VM and every path in and out of it. Its confined child, `afakt-workload-proxy`, reads what the guest sends. |
| Workload guest | The workload's Linux microVM. One or more containers run in it, and it's untrusted. |
| Inference server | Direction, with its design open: a component that runs models on GPU compute. Only the server calls it, over gRPC, behind the server's model APIs. |
| Temporal | Workflow histories and task queues. |
| NATS JetStream | The event stream, the session transcripts, a key-value store, and an object store for launch content. |
| Database | The records that need queries, fences, or transactions. SQLite in embedded mode and PostgreSQL in hosted mode. |
| Secret store | Secret values behind the secret store port, in the OS keychain first. The database stores their metadata, never the values. |

Each kind of state has one source of truth. Fenced and queryable state goes in the database, timers and turn order in Temporal, and transcripts, events, the link registry, and content in JetStream. Secret values go in the secret store. Repository files keep alarm and fault definitions.

### Names of long-running programs

Services and containers start `afakt-server` and `afakt-worker` directly, without `afakt`. The split into these programs is still a plan. Today, `afakt` contains the server and the worker. In these names, `NAME` is the role of any long-running program of afakt, such as `server` or `worker`:

| What | Name |
| --- | --- |
| Program, its folder in `cmd/`, systemd unit, and Windows service | `afakt-NAME` |
| launchd label | `dev.afakt.NAME` |
| Identifier in the macOS code signature | `dev.tbhb.afakt-NAME` |
| Log field `service` | `NAME` |
| OpenTelemetry `service.name`, once it exists | `afakt-NAME` |

## Server components (level 2)

![Server components](diagrams/structurizr-server.svg)

| Component | Responsibility |
| --- | --- |
| API server | REST under `/api/v1`, attach and exec streams, and the event watch. Admits every operation with Cedar and writes its audit entry. |
| Session owner | The one Agent Client Protocol (ACP) client of each session assigned to it. Appends the transcript and fences writer actions with the writer epoch. |
| LLM gateway | Binds each model request to its running launch and writes its record. Supplies the credential and forwards the request. Keeps the spend ledger and account state. |
| MCP gateway | One MCP endpoint per launch. Builds the launch's tool table once, then decides and records each call. Holds calls for approval and injects upstream credentials. Where afakt's own MCP server runs, in the server or in the guest, is open. |
| Link ends | Accept worker links and supervisor links, verify SVIDs and bind each stream to the launch that's running. |
| Certificate authority | Issues and renews SPIFFE X.509 SVIDs. |
| Committer | Proposed. Re-applies a launch's patch on a trusted mirror and makes the one signed commit. |
| Server workflows | The agent dispatcher, the session workflows, the outbox relay, alarm response, and the scheduled sweeps. |

## Worker components (level 2)

![Worker components](diagrams/structurizr-worker.svg)

| Component | Responsibility |
| --- | --- |
| Launcher activities | Prepare the workspace, provision the workload, run the harness, collect the result and clean up, on the worker's own task queue. |
| Artifact cache | Verified Open Container Initiative (OCI) artifacts by digest, such as guest and workspace images and parked disks, though the worker doesn't run a registry. |
| Warm pool | Booted single-use guests, ready for a launch to claim. |

## Workload supervisor components (level 2)

![Workload supervisor components](diagrams/structurizr-supervisor.svg)

The supervisor runs as two processes. `afakt-workload` holds the VM, the keys, and the worker's socket. It applies the egress floor and makes every connection, but never parses what the guest sends. `afakt-workload-proxy` reads everything the guest sends and has no rights of its own, so it can't open a file, a socket, or a program. The supervisor copies bytes between the proxy and the outside.

| Component | Responsibility |
| --- | --- |
| VM provider | Boots, pauses, snapshots, and destroys the guest with vz, `cloud-hypervisor`, or Host Compute Service (HCS), and hot-attaches its disks. |
| [Egress mediator](../../terms/egress-mediator.md) | Resolves names and checks them against the built-in deny list before applying Cedar policy. The supervisor dials an address it checked. |
| Forge broker | Serves fetches, without write access, of one repository with a short-lived token the guest never sees. The builder of workspace images clones through it. Whether a workspace's guest may also fetch through the broker is open. |

## Workload proxy components (level 2)

![Workload proxy components](diagrams/structurizr-proxy.svg)

| Component | Responsibility |
| --- | --- |
| Hop server | Ends the guest's Transport Layer Security (TLS) 1.3 session, and accepts only the client certificate of that workload's guest. Serves HTTP/2 for egress, control, and tunnels. Guards the host against a hostile guest with stream budgets, frame limits, and deadlines. |
| Proxy endpoints | The [model endpoint](../../terms/model-endpoint.md) receives connections to `llm.afakt.internal`. A separate endpoint receives tool calls to `mcp.afakt.internal`. They end the harness’s TLS. The proxy passes requests to the server over the supervisor connection. |

## Workload guest components (level 2)

![Workload guest components](diagrams/structurizr-guest.svg)

The diagram still shows `afakt-container-init`, which the design no longer has. `afakt-launch` takes its place.

| Component | Responsibility |
| --- | --- |
| s6 | Init process, with process ID 1. Orders and supervises containerd and `afakt-guest-agent`. Loads the eBPF hooks, reaps, and shuts down. |
| `afakt-guest-agent` | Dials the hop and mounts the workspace. Captures network traffic in full and answers DNS. Drives containerd. |
| `afakt-launch` (proposed) | Starts each harness and exec in a workload container. Applies Landlock, then becomes the command, so a container's command is its process ID 1. In a container without a command, that's `catatonit`. |
| Agent harness | Claude Code, Codex, or Antigravity. It runs headless or through its ACP adapter. Untrusted, like everything in the guest. |

## Packages (level 3)

| Layer | Packages | Contents |
| --- | --- | --- |
| Domain | `internal/domain/*` | Entities, rules, and every port, with dependencies on nothing outside the layer. |
| Application | `internal/app/*` | Use cases such as intake, dispatch, runner, session, workspace, the gateways, and alarms. |
| Workflows | `internal/workflow`, `internal/workflow/activities` | The Temporal workflows and activities. Activities are the one part that calls the app layer. |
| Inbound adapters | `internal/adapter/inbound/*` | The HTTP API, link ends, hop, and webhook receiver. |
| Outbound adapters | `internal/adapter/outbound/*` | Stores, Temporal, NATS, the secret store, identity, Cedar, egress, the VM providers, git, the forge, and the native harness tools. |
| Composition roots | `internal/cmd/<binary>/factory`, `internal/bootstrap/{server,worker,workload}` | Wire the command-line tool and each process. `cmd/afakt`, `cmd/afakt-server`, `cmd/afakt-worker`, and `cmd/afakt-workload` call them. |
| Guest | `internal/guest/*` | The guest agent and container init, linked with a small allowed set. |

CI enforces the dependency direction with `go-arch-lint` and `depguard`. Every adapter of a port must pass the same contract suite.
