---
type: Term
title: link balancer
x-afakt-id: 01majrkvr6f2e9676ncyxgfw87
description: A TCP balancer that passes worker and supervisor connections to servers.
x-afakt-term-status: approved
tags: [deployment, connections]
x-afakt-relations:
  distinct-from: [ingress-gateway.md]
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-24T00:53:29Z"
updated: "2026-12-24"
---

It passes the bytes through, so mutual Transport Layer Security (TLS) ends at a server. Client requests go to the [ingress gateway](ingress-gateway.md) instead. afakt plans it for hosted mode, but the balancer doesn't exist yet, and neither do the worker and supervisor connections. See the [deployment view](../engineering/architecture/07-deployment-view.md).
