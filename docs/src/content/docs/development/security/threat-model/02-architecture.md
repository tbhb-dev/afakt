---
type: Threat Model
title: "Architecture"
sidebar:
  order: 2
description: afakt's components on the seven MAESTRO layers, with the links between them and the paths that matter most.
tags: [afakt, security, threat-model, maestro]
status: draft
updated: "2026-12-22"
---

# Phase 2: Architecture

This phase follows MAESTRO's architecture analysis (playbook 06, phase 2). afakt is a multi-agent system. It uses the Model Context Protocol (MCP) through afakt's MCP gateway. The [architecture](../../architecture/index.md) describes the full building blocks, and this page keeps what the threat model needs.

## Layer mapping

| Layer | Components | Notes |
| --- | --- | --- |
| L1 Foundation models | Anthropic, OpenAI, and Google models, on the operator's subscriptions or provider API keys | Third parties host the models that agents use. Each launch picks its model. For its own model APIs, such as embeddings, afakt runs models on inference servers or calls a remote provider |
| L2 Data operations | Workspaces and workspace images. Prompts, `/context`, and `/input` in the object store. Session transcripts and archives, `/output` drafts, agent profiles and their snapshots, and the database | The repository checkout and the forge snapshot in `/context` are the model's main inputs |
| L3 Agent frameworks | Harnesses, such as Claude Code, Codex, and agy, driven over the Agent Client Protocol (ACP) by ACP adapters. Hooks, skills, and plugins. Rendered harness configuration, the session owner, the MCP gateway, and afakt's own MCP server | The harnesses run unattended, with their own sandboxes off. By default, the server refuses harness settings from a repository |
| L4 Deployment infrastructure | The afakt server and workers. The `afakt-workload` supervisor and its confined child, `afakt-workload-proxy`. In the guest, `afakt-guest-agent` and `afakt-container-init`. One VMM per operating system: vz on macOS and `cloud-hypervisor` on Linux, or the Host Compute Service on Windows. The Windows VM service, and the inference servers. Temporal, Postgres or SQLite, NATS JetStream, the Open Container Initiative (OCI) image cache and registry, the egress mediator, and the DNS stub | One microVM per workload. It has one egress path and no network interface on any operating system |
| L5 Evaluation and observability | The OpenTelemetry collector and its stores, gateway request records, alarms and fault management, the audit ledger, and the web control room | Each decision that grants or uses authority leaves a record before it takes effect |
| L6 Security and compliance | afakt's own CA, with SPIFFE IDs for the server, worker, supervisor, workload, and agent. Cedar at API admission and on each egress connection. The secret store behind an OS keychain port, the forge broker, the committer, and quarantine | The guest doesn't get credentials. Each identity comes from the server's records |
| L7 Agent ecosystem | The operator and the operator's workflows. Maker, reviewer, and responder agents. The forge, its webhooks, and its read and write tokens. The image registry, chat bridges, and preview and editor users | Agents meet through artifacts a workflow passes between them, and no other way |

## Components

| Component | Layer | Runs on |
| --- | --- | --- |
| afakt server: API, LLM gateway, MCP gateway, session owner, committer, preview proxy, CA, secret store | L4, L6 | Server host |
| Worker, with its Temporal activities, OCI cache, warm pool, and disk packing | L4 | Each worker host. A worker inside the server process enrolls like any other |
| `afakt-workload`, the supervisor. It controls the virtual machine. It stores its certificate key and the proxy CA key, and the forge read token while the broker is open. It also applies the deny list, resolves names, and connects | L4, L6 | Worker host, one per workload |
| `afakt-workload-proxy`, the workload proxy. It reads everything the guest sends. Each credential in it stops working when its workload ends. The model, API, and MCP proxies run in it | L4, L6 | Worker host, one per workload, as a confined child of the supervisor |
| The VMM. That's Apple's VM process, `cloud-hypervisor`, or the Windows VM worker process | L4 | Worker host, one per workload, confined |
| Windows VM service: creates, pauses, and destroys virtual machines for the supervisors | L4 | Windows worker hosts, as a privileged service |
| Inference server: runs models for afakt's model APIs | L1, L4 | Hosts the operator picks |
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
| Worker to `afakt-workload` | A local control socket under a fenced epoch. Each caller proves it has the workload's random control key. With `--local`, the `afakt` command takes the worker's place |
| `afakt-workload` to `afakt-workload-proxy` | A private pipe with a small, fixed set of messages. The supervisor copies bytes over it, and never passes a socket |
| `afakt-workload` to the Windows VM service | A local pipe that admits the worker's account. Requests contain a verb and a workload ID, plus a memory size |
| Guest link | vsock or hvsock, with TLS 1.3 pinned to a per-boot certificate. A proof keyed by a per-boot token covers the TLS exporter. The guest dials, and dials again after a lost session or an agent restart. The host accepts a new connection only with that proof, one at a time, and limits how often a guest may dial. The workload proxy ends the TLS |
| Guest control and tunnels | JSON-RPC 2.0 on one control stream, and one stream per exec, port, or transfer |
| ACP relay | The adapter's standard input and output, passed as bytes through the guest link and the supervisor link to the session owner. No other component decodes ACP |
| Model traffic | The harness's HTTPS to `llm.afakt.internal`. The model proxy ends it and forwards it on the supervisor link to the gateway, which adds the real credential |
| API traffic | `af` and other clients in the guest call `api.afakt.internal`. The API proxy strips any credential. The request goes on the supervisor link under the supervisor SVID, and the server binds it to the boot's agent |
| MCP traffic | The harness's MCP to `mcp.afakt.internal`. The MCP proxy ends it and forwards it to the MCP gateway, which stores each upstream credential |
| Egress | `CONNECT` and User Datagram Protocol (UDP) streams over the guest link. The workload proxy reads the request. The supervisor applies a fixed deny list, then Cedar, and dials |
| Forge webhook | The forge to the server's webhook route, with a keyed signature per repository |
| Backing services | Temporal over gRPC, plus Postgres and NATS, each authenticated |
| Server to inference server | gRPC over mutual TLS. Inference servers accept the afakt server's certificate and refuse others |

## Critical paths

1. **Model request.** Harness → model proxy → supervisor link → gateway, which adds the subscription credential or API key → provider. This path uses the most valuable credential and sends each prompt.
2. **Change out of a run.** The guest's patch and `commit-msg.md` → worker, which caps their size → committer, which applies them to its own mirror and signs → push with the forge write token. Agent output reaches the forge by this path and no other.
3. **Launch admission.** Caller → API → dispatcher → worker → workload. An admitted caller spends provider capacity and runs code on a worker.
4. **Guest egress.** Guest → `afakt-workload-proxy` → `afakt-workload` → internet. Anything in the guest can leave this way.
5. **Workspace image.** Push webhook → builder, with a broker clone and the repository bootstrap → image → later guests of that repository.
6. **Secret capture.** The operator's machine → native sign-in → the server's Unix socket → the secret store.
7. **Release.** Merged pull request, written and reviewed by agents → release → hosts update → trusted server, worker, and supervisor binaries. This way, an agent's change ends up in the trusted code on each host.
8. **Guest text into operations.** Harness telemetry and output → collector → alarm detection → an agent responder with operations authority.
9. **Virtual machine control.** Server → worker → control socket → supervisor → VMM, or the Windows VM service. Destroying or quarantining a virtual machine takes this path, because the workload proxy can read the supervisor link.
10. **Agent into the control plane.** `af` in the guest → API proxy → afakt REST API. Or the harness → MCP proxy → MCP gateway → afakt's own MCP server. Both act with the agent's entitlements.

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
| A5 | Guests have no network interface on any operating system, and each byte leaves through `afakt-workload` | A guest could bypass the egress deny list and the proxies, and the broker too |
| A6 | The hypervisor isolates a guest from its host and from other guests | A run can take over its own VMM. From there, the VMM's confinement alone protects the host and the other workloads |
| A7 | The control socket accepts a caller that has the workload's control key, and refuses others | A local process could pause or destroy VMs |
| A8 | The code matches this design for the parts it covers | Threats here miss real behavior. Phase 8 checks it |
| A9 | Temporal, Postgres, and NATS accept afakt's own services and refuse others | Tampering with workflows or state bypasses the API |

---

*An AI model drafted this threat model with the MAESTRO playbook. A qualified security professional must review it before anyone relies on it to decide production risks.*
