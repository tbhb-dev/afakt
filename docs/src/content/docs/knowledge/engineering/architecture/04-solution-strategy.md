---
description: The main choices behind afakt's design and the goals each one serves.
generated:
  - role: generated
    harness: claude-code:2.1.346
    model: anthropic:claude-opus-5-6
    effort: high
    surface: sdk-cli
    session: sha-256-64:a0ecb0699f263ff2
    at: "2026-12-24T01:10:00Z"
status: draft
updated: "2026-12-31"
tags: [afakt, architecture]
title: Solution strategy
type: Architecture Overview
sidebar: {order: 4}
---

# 4. Solution strategy

## Approach by goal

| Goal | Approach |
| --- | --- |
| Isolate | Each workload gets its own Linux microVM, with one or more containers in it and no network device. Its one path out is the guest-proxy connection. A child of its supervisor, `afakt-workload-proxy`, reads everything the guest sends. This trusted proxy resolves and checks each name against a fixed egress floor and Cedar policy, connects, and adds the credentials of the workload's entries. `afakt-workload` gets their values from the server without keeping a copy. afakt puts only placeholders into the guest. A later step puts the proxy in a sandbox. Model accounts, signing keys, and the credentials of the Model Context Protocol (MCP) gateway stay in the server. |
| Own once | Workflows own each launch from its creation to its cleanup. Every handover of authority raises a fencing token. Sessions use owner epochs and clients use writer epochs. Each instance of a workload has a [number](workloads/instances.md#counters), which is its fence. The store and the peers refuse stale holders. |
| Record | Every store write appends an outbox row in the same transaction. The gateways write a request or call record before anything goes upstream. Records, spans, logs, and errors share one W3C trace ID. |
| End | A launch's end commits first, and then afakt cuts its model access, tool calls, and streams. Quarantine severs a misbehaving workload's connections and revokes its authority. |
| Keep serving and tell | Workload supervisors keep running through worker restarts, and a new process adopts their guests. Upgrades hand over listening sockets without refusing connections. Faults get an automatic response first. A condition raises an alarm when it needs a responder. Alarms go to an agent responder before the operator, and other conditions stay alerts. |

## Structure

- **One program for each role.** `afakt` is the command that people use, `afakt-server` is the server, and `afakt-worker` is the worker. With everything in one program, each command started the server's code. That made `afakt` slow and large. The server never starts a worker. `afakt server start` and `afakt worker start` each start the corresponding program from the release. `afakt-workload` runs as one process per workload, with its child `afakt-workload-proxy`.
- **Control plane and data plane.** The server decides and orchestrates. Workers, guests and workload supervisors run the work and enforce the server's decisions.
- **Two modes, one design.** Embedded mode is one server with SQLite and embedded Temporal and NATS. In hosted mode, more than one server shares PostgreSQL, a Temporal cluster, and a NATS JetStream cluster. The design plans for more than one server in every part. The direction is to describe a deployment by the capabilities it enables instead of a named mode. That design is a draft. Until it settles, these pages keep the two terms.
- **Hexagonal layers.** Each use case declares the interfaces that it needs to the outside, and adapters provide them. Each process has a composition root that wires the two. The domain below them has only entities, values, errors, and pure rules. Contract suites require every adapter of an interface to behave the same way. See [Interfaces and adapters](08-crosscutting-concepts.md#interfaces-and-adapters).
- **API first.** The public interface is REST and JSON under `/api/v1`, written OpenAPI first. The web UI, the command-line tool, and automation use the same API.

## Technology choices

| Concern | Choice |
| --- | --- |
| Languages | Go for afakt programs and Swift for the planned Apple clients |
| Workflow engine | Temporal |
| Store | SQLite for embedded mode, PostgreSQL for hosted mode, with one schema |
| Events, transcripts, and content | NATS JetStream, with an event stream fed by the outbox and one capped stream per session transcript. Key-value and object stores keep content |
| Policy | The workload proxy checks the built-in deny list before applying [Cedar](../../terms/cedar.md) to egress requests. The API also uses Cedar for admission in this design. |
| Identity | afakt's own certificate authority, issuing SPIFFE X.509 SVIDs and short SVIDs as JSON Web Tokens (JWT) |
| Guest | s6 as Process Identifier (PID) 1, containerd, and the workload's containers |
| Links | Transport Layer Security (TLS) 1.3 and HTTP/2 streams carrying JSON-RPC 2.0 control and one stream per tunnel |
| Images | Open Container Initiative (OCI) artifacts in a per-worker cache, signed with cosign |
| Telemetry | OpenTelemetry, treated as product data in every mode |
| Web UI | React and TypeScript on the design system, embedded in the binary |

[Section 9](09-architecture-decisions.md) lists the decisions behind these choices.
