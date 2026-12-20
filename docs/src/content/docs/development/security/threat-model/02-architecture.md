---
type: Threat Model
title: "Architecture"
sidebar:
  order: 2
description: afakt's components on the seven MAESTRO layers, with the links between them and the paths that matter most.
tags: [afakt, security, threat-model, maestro]
status: draft
updated: "2026-12-20"
---

# Phase 2: Architecture

This phase follows MAESTRO's architecture analysis (playbook 06, phase 2). afakt is a multi-agent system. It uses the Model Context Protocol (MCP) through afakt's MCP gateway. The [architecture](../../architecture/index.md) describes the full building blocks, and this page keeps what the threat model needs.

## Layer mapping

| Layer | Components | Notes |
| --- | --- | --- |
| L1 Foundation models | Anthropic, OpenAI, and Google models, on the operator's subscriptions or provider API keys | Third parties host them. afakt doesn't fine-tune models or host weights. Each launch picks its model |
| L2 Data operations | Workspaces and workspace images. Prompts, `/context`, and `/input` in the object store. Session transcripts and archives, `/output` drafts, agent profiles and their snapshots, and the database | afakt has no vector store and doesn't retrieve documents for the model. The repository checkout and the forge snapshot in `/context` are the model's main inputs |
| L3 Agent frameworks | Harnesses, such as Claude Code, Codex, and agy, driven over the Agent Client Protocol (ACP) by ACP adapters. Hooks, skills, and plugins. Rendered harness configuration, the session owner, the MCP gateway, and afakt's own MCP server | The harnesses run unattended, with their own sandboxes off. By default, the server refuses harness settings from a repository |
| L4 Deployment infrastructure | The afakt server and workers. The `afakt-workload` supervisor, `afakt-guest-agent`, and `afakt-container-init`. The vz, Firecracker, and Windows Host Compute Service virtual machine monitors. Temporal, Postgres or SQLite, NATS JetStream, the Open Container Initiative (OCI) image cache and registry, the egress mediator, and the DNS stub | One microVM per workload. It has one egress path and no network interface |
| L5 Evaluation and observability | The OpenTelemetry collector and its stores, gateway request records, alarms and fault management, the audit ledger, and the web control room | Each decision that grants or uses authority leaves a record before it takes effect |
| L6 Security and compliance | afakt's own CA, with SPIFFE IDs for the server, worker, supervisor, workload, and agent. Cedar at API admission and on each egress connection. The secret store behind an OS keychain port, the forge broker, the committer, and quarantine | The guest doesn't get credentials. Each identity comes from the server's records |
| L7 Agent ecosystem | The operator and the operator's workflows. Maker, reviewer, and responder agents. The forge, its webhooks, and its read and write tokens. The image registry, chat bridges, and preview and editor users | Agents meet through artifacts a workflow passes between them, and no other way |

## Components

| Component | Layer | Runs on |
| --- | --- | --- |
| afakt server: API, LLM gateway, MCP gateway, session owner, committer, preview proxy, CA, secret store | L4, L6 | Server host |
| Worker, with its Temporal activities, OCI cache, warm pool, and disk packing | L4 | Each worker host |
| `afakt-workload`: virtual machine owner, guest-link server, egress mediator, DNS stub, model proxy, API proxy, MCP proxy, forge broker | L4, L6 | Worker host, one per workload |
| s6 as the guest's init process, with containerd and `afakt-guest-agent` under it | L4 | Guest |
| `afakt-container-init`, which starts each task and applies Landlock | L4 | Guest |
| Harness and ACP adapter | L3 | Guest container |
| Agent profiles and rendering | L3 | Server |
| Temporal workflows: dispatcher, launcher, session, build, park, release, outbox relay, alarm response | L4 | Server and workers |
| Database, object store, transcript streams | L2, L4 | Server or external |
| Committer | L6 | Server |
| Workspace builder, which handles the push webhook and broker clone, then runs the repository bootstrap | L2, L4 | Server and a builder workload |
| Telemetry stack | L5 | Server, workers, or external |
| Audit ledger | L5, L6 | Server and `afakt-workload` |
| Alarm responders | L5, L7 | Server |
| Previews, the editor, and terminals | L4, L7 | Server and guest |
| `afakt` command and web UI | L5, L7 | The operator's machines and browser |
| Release pipeline and self-update | L4, L6 | Forge CI and each host |

## Links

| Link | Protocol and authentication |
| --- | --- |
| Client to server | HTTPS, Server-Sent Events, and WebSocket on `/api/v1`, or a Unix socket. The server authenticates each request, and Cedar authorizes it |
| Worker link | gRPC over mutual Transport Layer Security (TLS) with worker SPIFFE Verifiable Identity Documents (SVIDs). A join grant that works once, then a long-lived enrollment key |
| Supervisor link | HTTP/2 over mutual TLS with supervisor SVIDs. The server binds each stream to the boot's agent from its own records |
| Worker to `afakt-workload` | An authenticated local socket under a fenced epoch |
| Guest link | vsock or hvsock, with TLS 1.3 pinned to a per-boot certificate. A proof keyed by a per-boot token covers the TLS exporter |
| Guest control and tunnels | JSON-RPC 2.0 on one control stream, and one stream per exec, port, or transfer |
| ACP relay | The adapter's standard input and output, passed as bytes through the guest link and the supervisor link to the session owner. No other component decodes ACP |
| Model traffic | The harness's HTTPS to `llm.afakt.internal`. The model proxy ends it and forwards it on the supervisor link to the gateway, which adds the real credential |
| API traffic | `af` and other clients in the guest call `api.afakt.internal`. The API proxy in `afakt-workload` injects the supervisor SVID, and the server binds the request to the boot's agent |
| MCP traffic | The harness's MCP to `mcp.afakt.internal`. The MCP proxy ends it and forwards it to the MCP gateway, which stores each upstream credential |
| Egress | `CONNECT` and User Datagram Protocol (UDP) streams over the guest link. Cedar checks each connection after a fixed deny list |
| Forge webhook | The forge to the server's webhook route, with a keyed signature per repository |
| Backing services | Temporal over gRPC, plus Postgres and NATS, each authenticated |

## Critical paths

1. **Model request.** Harness → model proxy → supervisor link → gateway, which adds the subscription credential or API key → provider. This path uses the most valuable credential and sends each prompt.
2. **Change out of a run.** The guest's patch and `commit-msg.md` → worker, which caps their size → committer, which applies them to its own mirror and signs → push with the forge write token. Agent output reaches the forge by this path and no other.
3. **Launch admission.** Caller → API → dispatcher → worker → workload. An admitted caller spends provider capacity and runs code on a worker.
4. **Guest egress.** Guest → mediator → internet. Anything in the guest can leave this way.
5. **Workspace image.** Push webhook → builder, with a broker clone and the repository bootstrap → image → later guests of that repository.
6. **Secret capture.** The operator's machine → native sign-in → the server's Unix socket → the secret store.
7. **Release.** Merged pull request, written and reviewed by agents → release → hosts update → trusted server, worker, and supervisor binaries. This way, an agent's change ends up in the trusted code on each host.
8. **Guest text into operations.** Harness telemetry and output → collector → alarm detection → an agent responder with operations authority.
9. **Agent into the control plane.** `af` in the guest → API proxy → afakt REST API. Or the harness → MCP proxy → MCP gateway → afakt's own MCP server. Both act with the agent's entitlements.

## Agentic considerations

- **Non-determinism meets determinism** at these points:
  - the session owner, where ACP bytes enter a workflow
  - the committer, where a patch becomes a signed commit
  - the gateway, where model requests spend a provider account
  - the posting step, where `pr-review.json` becomes a review
  - afakt's MCP server, where tool calls become control-plane operations
  - alarm responders, where model actions become operations
- **Autonomy boundary.** Inside the guest, agents act alone. Leaving the guest needs a workflow or the operator. That covers commits and pushes and posting reviews. Releasing workloads and writing secrets also need one.
- **Identity propagation.** The server derives identity from the link and its own records, never from the guest. Inside the guest, any process acts as the boot's agent. A different agent needs a new boot.
- **Agent-to-agent.** Agents have no direct channel. A different agent in the same workload gets a new boot and inherits the disks, as untrusted input. Relaunches of the same agent share the boot.

## Architecture assumptions

| ID | Assumption | Impact if wrong |
| --- | --- | --- |
| A5 | Guests have no network interface, and each byte leaves through `afakt-workload` | A guest could bypass the egress deny list and the proxies, and the broker too |
| A6 | The hypervisor isolates a guest from its host and from other guests | Any run can compromise its host |
| A7 | The socket between worker and supervisor admits the worker and no other process | A local process could drive VMs |
| A8 | The code matches this design for the parts it covers | Threats here miss real behavior. Phase 8 checks it |
| A9 | Temporal, Postgres, and NATS accept afakt's own services and refuse others | Tampering with workflows or state bypasses the API |

---

*An AI model drafted this threat model with the MAESTRO playbook. A qualified security professional must review it before anyone relies on it to decide production risks.*
