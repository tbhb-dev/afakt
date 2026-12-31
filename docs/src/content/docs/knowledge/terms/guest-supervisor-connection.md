---
type: Term
title: guest-supervisor connection
x-afakt-id: 01majw4zxaeycb1x25gmdkyrq2
description: The connection that a workload guest opens to its supervisor on the host.
x-afakt-term-status: approved
tags: [connections]
x-afakt-synonyms:
  - label: hop
    status: deprecated
x-afakt-relations:
  distinct-from: [supervisor-server-connection.md]
generated:
  by: codex/gpt-6.2-sol
  at: "2026-12-30T16:28:36Z"
updated: "2026-12-30"
---

Today, `afakt-guest-init` opens one VM socket connection to [`afakt-workload`](afakt-workload.md) for each boot, and signs in with the certificate of that boot. Control messages and command input and output travel over HTTP/2 with Transport Layer Security (TLS) 1.3. Workloads can open `CONNECT` [tunnels](tunnel.md) to public addresses and to their model. See the [control API](../engineering/architecture/workloads/vm-control-api.md#connection). Once [`afakt-workload-proxy`](afakt-workload-proxy.md) exists, the supervisor [passes the connection on](../rfcs/0019-workload-trust-boundary/processes.md#sockets-that-the-supervisor-passes-on), and it ends in the proxy as the guest-proxy connection. From there, the proxy calls a site itself, or uses the [proxy-server connection](proxy-server-connection.md), for example for a model request. It isn't the [supervisor-server connection](supervisor-server-connection.md), which carries afakt's own traffic between the supervisor and the server, such as credentials, and none of the guest's requests.
