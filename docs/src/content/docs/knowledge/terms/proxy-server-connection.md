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
updated: "2027-01-01"
---

On `main`, [`afakt-workload-proxy`](afakt-workload-proxy.md) exists as `afakt-workload-proxy-next`. For a workload with an LLM profile, it encrypts a connection with TLS and sends model requests with a token for models, on a socket that [`afakt-workload`](afakt-workload.md) opens for it. The proxy opens that connection only when a request needs it. After 2 minutes without a request, the server ends it. If the request that asked has given up before the socket arrives, the proxy still connects, and the server ends that connection after 10 seconds unless a request comes. In afakt's plan, the proxy acts as the HTTP/2 client of [`afakt-server`](afakt-server.md) for all guest-originated gateway requests and tunnels. Using a separate client path isolates the supervisor's own control identity and interface from guest traffic. See [supervision](../engineering/architecture/workloads/supervision.md) and [network egress](../engineering/architecture/workloads/network-egress.md).
