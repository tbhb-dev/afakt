---
type: Term
title: proxy-server connection
x-afakt-id: 01mb3sw621f78bq85kc8z545va
description: The planned connection path from a workload proxy to the server for guest requests and tunnels.
x-afakt-term-status: draft
tags: [connections]
generated:
  by: antigravity/gemini-helium
  at: "2026-12-30T15:45:00Z"
updated: "2026-12-30"
---

[`afakt-workload-proxy`](afakt-workload-proxy.md) doesn't exist yet, so nothing opens this connection today. In afakt's plan, the proxy acts as the HTTP/2 client for guest-originated gateway requests and tunnels, opening streams through a pipe carried over the encrypted connection that [`afakt-workload`](afakt-workload.md) maintains to [`afakt-server`](afakt-server.md). Using a separate client path isolates the supervisor's own control identity and interface from guest traffic. See [supervision](../engineering/architecture/workloads/supervision.md) and [network egress](../engineering/architecture/workloads/network-egress.md).
