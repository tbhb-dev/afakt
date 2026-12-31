---
description: Where afakt's architecture decisions are recorded, and the decisions the destination design rests on.
status: draft
updated: "2026-12-31"
tags: [afakt, architecture]
title: Architecture decisions
type: Architecture Overview
generated:
  - role: generated
    harness: claude-code
    model: anthropic:claude-opus-5-6
    at: "2026-12-25T03:39:33Z"
sidebar: {order: 9}
---

# 9. Architecture decisions

afakt records each decision as its own file, as the [guide on decision records](../guides/decision-records.md) describes. The decisions below don't have records yet. Each decision gets a record later, and this page then links it.

## Execution

- Temporal workflows run every stage from the start, with no stand-in loops.
- Each agent launch runs in a microVM: vz on macOS, `cloud-hypervisor` on Linux, and Host Compute Service (HCS) on Windows. The driver interface and the shared amd64 kernel keep Firecracker possible later.
- A workload supervisor, `afakt-workload`, runs each workload in its own process. The VM keeps running when a worker restarts.
- The supervisor splits into `afakt-workload` and a child, `afakt-workload-proxy`, that reads everything the guest sends. The proxy is on the trusted side. Its sandbox, the last line of defense, comes after the first version. On macOS, that's a custom sandbox profile.
- Only Windows worker hosts get a privileged helper. Linux workers run without root.
- s6 is the guest's `PID 1`.
- A workload is one microVM with one or more containers in it. The containers share its network, and start and end with each instance. Those in `containers` mount the [workspace](workspaces/volume.md#the-volume), while init containers and sidecars mount it only if they ask.
- A worker is always the program `afakt-worker`. The server never starts one. On the server's own machine, a worker joins with a worker token and gets its identity like any other.
- Only a conversation stops when nobody uses it. afakt suspends its instance [between turns](workloads/instances.md#idle-conversations) and keeps its disks.

## Network and credentials

- A guest has no network device. Everything it sends leaves over the guest-proxy connection.
- Each workload's proxy applies its own mediator behind a fixed egress floor that no policy can lift. It applies the network rules and adds credentials, and it connects to sites directly.
- afakt never puts a credential into a guest. The LLM gateway and the Model Context Protocol (MCP) gateway hold model and tool credentials. The LLM gateway binds each model request to the instance that sends it, and to the instance's launch if there is one. The MCP gateway binds each tool call to its running launch. For the entries of [`credentials`](../../rfcs/0009-credential-brokering/index.md), the supervisor receives the authorized values and passes them to the proxy, without keeping a copy.
- Interactive sessions use each harness's Agent Client Protocol (ACP) adapter. The server's session owner is the one process that runs the ACP client.

## Records and interfaces

- The public API is REST and JSON under `/api/v1`, written OpenAPI first.
- The database's outbox is the event record, and NATS fans events out without keeping them as the record.
- The JetStream key-value store holds the connection registry.
- Every API operation [specifies](audit/adding-an-action.md#statement-of-an-api-operation) the audit records it writes, or why it has none.
- Each grant of a credential has one audit record, and each model request points to its grant's.
- State machine columns use the names `state`, `from_state`, and `to_state`.
- Errors include a W3C trace ID, and that ID is the request ID the web UI shows.

## Changes and releases

- An agent commits in its workspace and never pushes. A one-off workload on a snapshot of the agent's workload [pushes](workloads/snapshots.md#the-build-workflow).
- `afakt`, `afakt-server`, and `afakt-worker` are three programs, so the command that people use contains no server code. `afakt-workload` is a program of its own too. It runs the VMs and starts `afakt-workload-proxy` beside each one, which applies the egress floor.
- afakt builds its own guest kernel.
