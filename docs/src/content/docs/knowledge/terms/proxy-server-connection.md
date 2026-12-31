---
type: Term
title: proxy-server connection
x-afakt-id: 01mb3sw621f78bq85kc8z545va
description: The planned connection of its own from a workload proxy to the server, for the guest's requests to afakt and for what the server opens.
x-afakt-term-status: draft
tags: [connections]
generated:
  by: antigravity/gemini-helium
  at: "2026-12-30T15:45:00Z"
updated: "2026-12-30"
---

The released `afakt-workload` is one process, and doesn't have this connection. In the [new programs of RFC-0018](../rfcs/0018-module-layout/index.md), which aren't the ones in use yet, [`afakt-workload-proxy`](afakt-workload-proxy.md) is a second process, without a sandbox. It opens the server's Unix socket itself, without encryption, for model requests. In the approved design, the proxy has [a connection of its own](../rfcs/0019-workload-trust-boundary/processes.md#connections-to-the-server) to [`afakt-server`](afakt-server.md), apart from the [supervisor-server connection](supervisor-server-connection.md). The guest's model requests take it. Later, so do its signatures and name lookups, as well as the commands and published ports that the server opens. A request to a site doesn't take it, because the proxy calls the site itself. Even when a guest fills this connection with its own requests, an order to take a credential back still gets through on the other one. [`afakt-workload`](afakt-workload.md) can open the socket and [pass it on](../rfcs/0019-workload-trust-boundary/processes.md#sockets-that-the-supervisor-passes-on), and the proxy speaks over it as the client. In the first version, it's the server's Unix socket on the same host, without TLS, and only model requests take it. Later, the server shows a certificate there, and the proxy [a token for one service](../rfcs/0023-spiffe-identities/tokens-and-routes.md#audiences). See [network egress](../engineering/architecture/workloads/network-egress.md).
