---
type: Term
title: supervisor-server connection
x-afakt-id: 01majw4zxdfwfv0hghpn081qyw
description: The connection that a supervisor opens to the server.
x-afakt-term-status: approved
tags: [connections]
x-afakt-synonyms:
  - label: supervisor link
    status: deprecated
  - label: supervisor connection
    status: deprecated
x-afakt-relations:
  distinct-from: [worker-server-connection.md, proxy-server-connection.md]
generated:
  by: antigravity/gemini-helium
  at: "2026-12-30T15:45:00Z"
updated: "2026-12-30"
---

Today, `afakt-server` listens on the Unix socket `link.sock` on macOS and Linux. That socket has no TLS, and accepts model requests, repository fetches, worker reports, and reserved-start calls over HTTP. In afakt's plan, the supervisor opens HTTP/2 over mutual TLS directly to the server for control requests and audit records. Unlike the [worker-server connection](worker-server-connection.md), this path bypasses the worker. A model's answer continues if the worker restarts. Guest gateway requests and tunnels use the [proxy-server connection](proxy-server-connection.md) instead, opened by the proxy as streams through a pipe over the supervisor's encrypted connection. See [network egress](../engineering/architecture/workloads/network-egress.md) and [workload identity](../engineering/architecture/workloads/identity.md).
