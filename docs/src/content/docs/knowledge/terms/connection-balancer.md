---
type: Term
title: connection balancer
x-afakt-id: 01majrkvr6f2e9676ncyxgfw87
description: A TCP balancer that passes the connections of workers, supervisors, and workload proxies to servers.
x-afakt-term-status: approved
tags: [deployment, connections]
x-afakt-relations:
  distinct-from: [ingress-gateway.md]
generated:
  by: antigravity/gemini-helium
  at: "2026-12-30T15:45:00Z"
updated: "2026-12-30"
---

It passes the bytes through, so Transport Layer Security (TLS) ends at a server. On the [worker-server connection](worker-server-connection.md), a worker that has joined shows a certificate, and so does the server, which is mutual TLS. On the [supervisor-server connection](supervisor-server-connection.md) and the [proxy-server connection](proxy-server-connection.md), the server shows its certificate, and [authenticates the token of each request](../rfcs/0023-spiffe-identities/tokens-and-routes.md#services-and-addresses). Client requests go to the [ingress gateway](ingress-gateway.md) instead. afakt plans the balancer for hosted mode, but it doesn't exist yet, and neither do these encrypted connections. See the [deployment view](../engineering/architecture/07-deployment-view.md).
