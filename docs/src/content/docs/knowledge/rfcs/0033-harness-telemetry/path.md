---
type: RFC Page
title: The path of harness telemetry
description: Each hop from Claude Code, Codex, or agy to the operator's collector, with the program that listens and the proof of the sender.
x-afakt-id: 01mb8fgmdkefbs2fy7ncsv34mp
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2027-01-01T11:30:00Z"
x-afakt-relations: {part-of: [index.md]}
tags: [observability, workloads, security]
sidebar: {label: The path, order: 1}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# The path of harness telemetry

![In the workload guest, three harnesses use OTLP over HTTP. Every harness sends logs to the guest agent. Claude Code also sends traces and metrics. Codex adds metrics. agy adds traces. From there, the guest-proxy connection takes them to the workload proxy on the worker's computer, which sends each export over the proxy-server connection to the afakt server. The proxy sends each export with a token for telemetry, which the server issues to the supervisor, and the supervisor passes to the proxy over a pipe. With the instance from the token and the launch from its database, the server filters the records and sends them with the OpenTelemetry Protocol (OTLP) over gRPC to the operator's collector. Model requests take the same first two hops, and go from the server to the Internet.](./path.d2)

Claude Code, Codex, and agy use this path for their configured native exports. The request's address ends in `/v1/logs`, `/v1/traces`, or `/v1/metrics`.

## The hops

| Hop | Who listens | Connection | What proves the sender |
| --- | --- | --- | --- |
| Harness to guest agent | The guest agent, which [captures](../../engineering/architecture/workloads/network-egress.md#capture-in-the-guest) the connection to `otel.afakt.internal:443` | Inside the virtual machine. The harness's Transport Layer Security (TLS) ends at the proxy, with a certificate of the workload's own authority | Nothing. Any program in the workload can send |
| Guest agent to proxy | `afakt-workload-proxy` | The guest-proxy connection, HTTP/2 over TLS 1.3 on a virtual socket | The keys of this boot. One proxy serves one instance |
| Proxy to server | The server's [workload API](../0023-spiffe-identities/tokens-and-routes.md#workload-api) | The [proxy-server connection](../../terms/proxy-server-connection.md), which the model route uses under RFC 0023 | A token for the audience `telemetry`, as [below](#the-token) |
| Server to collector | The operator's collector | OTLP over gRPC, to the URL in `OTEL_EXPORTER_OTLP_ENDPOINT` of the server. `https` encrypts it | The headers in `OTEL_EXPORTER_OTLP_HEADERS`, as for the server's own telemetry |

**Only the server has the collector's credential.** The address and the headers are settings of the server. No workload, proxy, supervisor, or worker gets them.

**afakt doesn't open a new port.** The workload API has its address already, and no program on the worker or in the server listens for a harness.

**Linux, macOS, and Windows are the same here.** The guest runs Linux on each, and model requests already use the guest-proxy connection. Telemetry doesn't need code in a driver. On every computer, the server's own too, telemetry [waits for model requests to come with their instance](steps.md#the-instance-on-the-model-route).

## The token

**The route has a token from its first build.** It's a token of RFC 0023 for the audience `telemetry`, with the same [claims and lifetime](../0023-spiffe-identities/tokens-and-routes.md#claims) as the one for `llm`.

- **It gets to the proxy the same way as the one for `llm`.** The supervisor requests both from the server, and passes them on together. Both stay outside the guest.
- **An instance gets one if the provider of its LLM profile is `claude-code`, `codex`, or `agy`** (proposed), because only those [send telemetry](harness-settings.md#files).
- **The server takes the identity from the token, and the proxy states none.** A proxy that a guest took over must not be able to name another workload. As on every route, that also [relies on the proxy's sandbox](../0023-spiffe-identities/changes-and-plan.md#steps).
- **The server refuses the token of an ended or quarantined instance,** by [check 6 of RFC 0023](../0023-spiffe-identities/tokens-and-routes.md#checks-of-a-token). This route has no exception.

## The proxy

1. It ends TLS for `otel.afakt.internal` as it does for `llm.afakt.internal`.
2. It accepts `POST /v1/logs`, `/v1/traces`, and `/v1/metrics` with a protobuf body. Other requests get a refusal.
3. It reads the body under the [limits](limits.md) and puts it in a queue in memory.
4. **Then it answers the harness at once.**
5. Later, it sends each export, unread, to the server as `POST /v1/telemetry/{signal}` with its token for telemetry.

The proxy doesn't parse OTLP, and doesn't add to what the workload says. A proxy that a guest took over can change, drop, or invent its own workload's telemetry, so telemetry doesn't prove what a workload did.

**The proxy's memory has raw exports** until the server has filtered them, with any prompt, tool content, error text, or secret in them.

The proxy doesn't write its queue to a file (proposed). Exports that it can't send wait in memory, up to the [size of the queue](limits.md#limits). At a stop it has 5 seconds, and then the rest goes with the process.

**A block of the workload's network stops telemetry too** (proposed), as it stops model requests in the [egress block](../../engineering/architecture/workloads/containment.md#egress-block), which `main` doesn't have yet. Commands and the control connection go on. For telemetry, the proxy refuses new connections to `otel.afakt.internal` and ends the open ones. It still sends what it had taken before the block, because those exports go to the operator's own server and show what the workload did.

After the guest stops, the proxy gets up to 5 seconds to send what's in its queue. The supervisor waits for that before it ends, and the worker reports the instance's end only after the supervisor has ended. That way, the token still passes when the last exports arrive.

## The server

1. It [checks the token](../0023-spiffe-identities/tokens-and-routes.md#checks-of-a-token), which identifies the workload and its instance.
2. In its own records, the server finds the launch that's bound to that instance. A harness's last exports arrive after its launch has ended, so this route doesn't need a running one. Agent identity already [accepts telemetry](../../engineering/architecture/agents/identity.md#attribution-of-a-request) without a launch.
3. Of the body, it reads at most 4 MiB, and [counts what's in the export before it parses it](limits.md#counting-before-parsing).
4. Parsing discards the fields that the server's protobuf types don't know.
5. It [removes](identity-and-content.md#what-passes) claims, content, and bodies, records each known field [as its type allows](identity-and-content.md#types-of-known-fields), and [sets the identity](identity-and-content.md#identity).
6. It runs the [filter for secrets](identity-and-content.md#secrets) over what's left, and then cuts the strings.
7. The records go into a queue for the collector.
8. Then it answers the proxy. A request never waits for the collector, so an answer doesn't show that the collector got anything.

Without a collector's URL, the server discards the records and counts them.

## Rejected ways

| Way | Why not |
| --- | --- |
| An address on the worker, as [observability](../../engineering/architecture/observability/index.md#the-path-from-each-source) proposes today | In the [workload design](../0019-workload-trust-boundary/processes.md#who-does-what), a guest's data doesn't pass through the worker or the supervisor. The address would be a new listener on each host, which also has to learn which workload sends |
| The proxy or the worker sends to the collector | A hostile guest attacks the proxy, which for that reason can't be the program that says which workload sent. Each worker would need the collector's address, and perhaps its token. The proxy would also parse OTLP and link more packages |
| Through the supervisor-proxy pipe | The supervisor reads nothing from the guest, and [limits what the proxy can make it write](../../engineering/architecture/workloads/vm-hardening.md#supervisor). One export of Codex was about 150 KiB in a trial |
| A first version without a token, over `link.sock`, where the proxy states the workload's ID | A proxy that a guest took over could name another workload |
| A collector linked into the server, in the first version | [It adds about 18 MB, and its latest version conflicts with a library of the built-in Temporal](../../engineering/architecture/observability/index.md#choices-that-are-open). The identity and content rules would still be afakt's code. When a collector comes, it takes the place of the relay's sender, and the sender goes in the same change |

## Beside the model route

A model request and an export share the guest's capture, the guest-proxy connection, the proxy's TLS, and the proxy-server connection. Their names, routes, audiences, and limits differ. Before any export, model requests use the [authenticated workload API](steps.md#the-instance-on-the-model-route) and the gateway gets the instance from it. A raw export can contain a credential in an error message while it waits in the proxy's memory. The server removes credentials the [filter](identity-and-content.md#secrets) finds before it sends the export to the collector. afakt doesn't set a [`traceparent`](harness-settings.md#traceparent) for a harness. This RFC filters telemetry only, and the model route passes answers on as before.
