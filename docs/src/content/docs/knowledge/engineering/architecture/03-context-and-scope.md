---
description: The people and systems afakt talks to, and over which interfaces.
generated:
  - role: generated
    harness: claude-code:2.1.353
    model: anthropic:claude-opus-5-5
    effort: medium
    surface: cli
    session: sha-256-64:6b1619eb031cf87a
    at: "2026-12-20T16:14:34Z"
status: draft
updated: "2026-12-31"
tags: [afakt, architecture]
title: Context and scope
type: Architecture Overview
sidebar: {order: 3}
---

# 3. Context and scope

## Business context

The view `context` in [workspace.dsl](workspace.dsl) shows afakt with the people and systems around it.

![System context](diagrams/structurizr-context.svg)

| Partner | Exchange with afakt |
| --- | --- |
| Operator | Signs in model accounts and starts agent work. Steers it, and attaches to sessions. Answers tool approvals and alarms. Can see and stop everything. |
| Caller | A person, an agent, or an automation. Creates agent tasks and conversations, and reads the results, output, and transcripts of their launches. |
| Model providers | Receive the model requests the LLM gateway forwards for the harnesses, and answer the usage reports afakt reconciles spend against. afakt never starts provider traffic of its own beyond those reports. |
| Forge | Hosts the repositories and sends webhooks. A workload's proxy connects to the forge itself. It checks each request against the workload's [entries](../../rfcs/0009-credential-brokering/rules.md), and a matching one gets the credential. A separate workload, from a snapshot of the maker's, [pushes the selected signed commit](workloads/snapshots.md#the-build-workflow). The [first version](../../rfcs/0019-workload-trust-boundary/steps.md#the-first-version) has only GitHub's API with a stored token. Reading with Git, signing, and pushing come later. |
| Model Context Protocol (MCP) upstreams | Remote MCP servers. The MCP gateway calls their tools for agents, with credentials the guest never sees. |
| Image registry | Serves afakt's releases and its signed guest images and workload images. |
| Telemetry stack | Receives afakt's OpenTelemetry data in hosted mode. Embedded mode keeps telemetry in afakt's own store. |
| Internet | Package indexes and other sites a workload may connect to. The workload's proxy checks each connection against the egress floor and policy, and makes it. |

The [planned Apple clients](../../rfcs/0032-apple-clients/index.md) connect to the server the operator selects. Only the Mac app controls local services. If the operator selects a different server in a window, the local worker still takes work from the server it joined. The iPhone and iPad apps let the operator review evidence and answer requests away from the Mac.

## Technical context

| Interface | Transport |
| --- | --- |
| Public API | REST and JSON under `/api/v1`, written OpenAPI first, on the ingress gateway, and on a local socket. |
| Event watch and logs | Server-sent events. |
| Session attach, exec, and port forwarding | One WebSocket per stream, from the command-line tool or the browser to the server. |
| Forge webhooks | HTTPS `POST` to the server, [each with a signature](github-webhooks/index.md). |
| [Worker-server connection](../../terms/worker-server-connection.md) | HTTP over mutual Transport Layer Security (TLS), dialed by the worker. The answers to its [reports](workloads/scheduling.md#reports) have the reservations and stops. |
| [Supervisor-server connection](../../terms/supervisor-server-connection.md) | HTTP/2 over TLS, opened by `afakt-workload`, for management traffic, such as the values of the workload's entries and its audit records. Later, the server shows a certificate, and the supervisor shows a [token](../../rfcs/0023-spiffe-identities/index.md). |
| [Proxy-server connection](../../terms/proxy-server-connection.md) | HTTP/2 over TLS from `afakt-workload-proxy`, on a socket that the supervisor opens: model requests, signatures, name lookups, tunnels, and the commands and published ports that the server opens. Later, the proxy shows a token for each service. |
| [Guest-proxy connection](workloads/vm-control-api.md) | TLS 1.3 and HTTP/2 over the VM socket, dialed by the guest. Today, the guest answers lookups with its own addresses, and egress goes over it as `CONNECT` with the name, which the host resolves. A control stream and tunnels run over it too. afakt plans to forward lookups as DNS over HTTPS. In the design, the guest checks the proxy's certificate and shows none, and then serves HTTP, with the proxy as the client. Until a [later step](../../rfcs/0019-workload-trust-boundary/processes.md#needs-of-the-guests-http-api), both ends show a certificate of the boot. |
| Model and tool traffic | HTTPS from the server's gateways to providers and MCP upstreams. |
| Telemetry | OpenTelemetry Protocol (OTLP), from harnesses to the worker's telemetry endpoint and from the server to the telemetry stack. |
| Health | `GET /api/v1/health` on the API. |

In RFC-0019's [first version](../../rfcs/0019-workload-trust-boundary/steps.md#the-first-version), both connections are the server's Unix socket, which both processes use as the same user, and the supervisor shows the worker's claim.

A guest has no network device and no listener. It dials its own workload proxy, and nothing dials into it. Inside a guest, the reserved names `llm.afakt.internal` and `mcp.afakt.internal` reach the gateways through the workload proxy's endpoints, and `dns.afakt.internal` answers locally.

Today, for a direct agent launch, the server checks the caller's Unix credentials and the LLM profile before starting `AgentLauncher` on `agents/<worker>`. Temporal records the prompt, the profile name, and the run's result in its history, and the same user reads the result from the server on its Unix socket. The worker uses the launch's image digest and passes the prompt to `claude -p` on its standard input. Model requests take the supervisor-server connection to the server's gateway, where the profile supplies the credential.

## Out of scope

External systems host repositories, run CI, hold the model provider accounts, and run the image registry. Workflows on top of the execution layer, such as issues, pull requests and reviews, use afakt's API like any other caller.
